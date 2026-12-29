package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/secondarykey/habu/api"
	"golang.org/x/sys/windows"
)

const iconSize = 64 // 画面では 20px。画面の拡大率が大きくても、ぼやけないように

var (
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	shlwapi = windows.NewLazySystemDLL("shlwapi.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	user32  = windows.NewLazySystemDLL("user32.dll")

	procExtractIconEx    = shell32.NewProc("ExtractIconExW")
	procCreateItem       = shell32.NewProc("SHCreateItemFromParsingName")
	procAssocQueryString = shlwapi.NewProc("AssocQueryStringW")
	procGetObject        = gdi32.NewProc("GetObjectW")
	procGetDIBits        = gdi32.NewProc("GetDIBits")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procGetDC            = user32.NewProc("GetDC")
	procReleaseDC        = user32.NewProc("ReleaseDC")

	errNoIcon = errors.New("アイコンが入っていません")
)

// openerIcon は「開く」ボタンのアイコンを、この PC に入っているものから PNG で取り出す。terminal は terminal() の icon。
func openerIcon(id, program, terminal string) ([]byte, error) {
	defer useCOM()()
	switch id {
	case api.OpenClaude:
		return protocolIcon("claude")
	case api.OpenCode:
		return protocolIcon("vscode")
	case api.OpenFolder:
		dir, err := windows.GetWindowsDirectory()
		if err != nil {
			return nil, err
		}
		return shellIcon(filepath.Join(dir, "explorer.exe"))
	case api.OpenTerminal:
		return shellIcon(terminal)
	}
	file, err := exec.LookPath(program)
	if err != nil {
		return nil, err
	}
	return shellIcon(file)
}

// protocolIcon は、scheme: のリンクを開くアプリのアイコン。
func protocolIcon(scheme string) ([]byte, error) {
	const executable, appID = 2, 21 // ASSOCSTR_EXECUTABLE、ASSOCSTR_APPID
	file, err := association(scheme, executable)
	if err == nil {
		var b []byte
		if b, err = shellIcon(file); err == nil {
			return b, nil
		}
	}
	// ストアの形(MSIX)で入れたアプリは、exe ではなくアプリの ID から取り出す
	id, e := association(scheme, appID)
	if e != nil {
		return nil, errors.Join(err, e)
	}
	return shellIcon(`shell:AppsFolder\` + id)
}

func association(scheme string, what uintptr) (string, error) {
	const isProtocol = 0x1000 // ASSOCF_IS_PROTOCOL
	p, err := windows.UTF16PtrFromString(scheme)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	r, _, _ := procAssocQueryString.Call(isProtocol, what, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		return "", syscall.Errno(r)
	}
	return windows.UTF16ToString(buf), nil
}

// shellIcon は、エクスプローラーに出るのと同じアイコン。name はファイルの場所か、shell: で始まるもの。
// どれも同じ絵になるもの(アイコンの無い exe・.cmd など)は errNoIcon にする。
func shellIcon(name string) ([]byte, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".exe":
		if n, _, _ := procExtractIconEx.Call(uintptr(unsafe.Pointer(p)), ^uintptr(0), 0, 0, 0); uint32(n) == 0 {
			return nil, errNoIcon
		}
	case ".cmd", ".bat", ".com", ".ps1":
		return nil, errNoIcon
	}

	// IShellItemImageFactory。使うのは Release(2)と GetImage(3)だけ
	iid := windows.GUID{Data1: 0xbcc18b79, Data2: 0xba16, Data3: 0x442f, Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b}}
	var item *struct{ vtbl *[4]uintptr }
	if r, _, _ := procCreateItem.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&item))); r != 0 {
		return nil, syscall.Errno(r)
	}
	defer syscall.SyscallN(item.vtbl[2], uintptr(unsafe.Pointer(item)))
	const iconOnly = 0x4                              // SIIGBF_ICONONLY
	size := uintptr(iconSize) | uintptr(iconSize)<<32 // SIZE を値で渡す。64 ビットでは1つの引数になる
	var bitmap uintptr
	if r, _, _ := syscall.SyscallN(item.vtbl[3], uintptr(unsafe.Pointer(item)), size, iconOnly, uintptr(unsafe.Pointer(&bitmap))); r != 0 {
		return nil, syscall.Errno(r)
	}
	defer procDeleteObject.Call(bitmap)
	return bitmapPNG(bitmap)
}

func bitmapPNG(bitmap uintptr) ([]byte, error) {
	var info struct { // BITMAP
		Type, Width, Height, WidthBytes int32
		Planes, BitsPixel               uint16
		Bits                            uintptr
	}
	if r, _, _ := procGetObject.Call(bitmap, unsafe.Sizeof(info), uintptr(unsafe.Pointer(&info))); r == 0 || info.Width <= 0 || info.Height <= 0 {
		return nil, errNoIcon
	}
	header := struct { // BITMAPINFOHEADER と、使わない色の表
		Size                         uint32
		Width, Height                int32
		Planes, BitCount             uint16
		Compression, SizeImage       uint32
		XPelsPerMeter, YPelsPerMeter int32
		ClrUsed, ClrImportant        uint32
		Colors                       [4]uint32
	}{Size: 40, Width: info.Width, Height: -info.Height, Planes: 1, BitCount: 32} // 高さを負にすると、上の行から並ぶ
	m := image.NewNRGBA(image.Rect(0, 0, int(info.Width), int(info.Height))) // 色には、透明度が掛かっていない
	dc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, dc)
	if r, _, _ := procGetDIBits.Call(dc, bitmap, 0, uintptr(info.Height), uintptr(unsafe.Pointer(&m.Pix[0])), uintptr(unsafe.Pointer(&header)), 0); r == 0 {
		return nil, errNoIcon
	}
	clear := true
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+2] = m.Pix[i+2], m.Pix[i] // BGRA から RGBA へ
		clear = clear && m.Pix[i+3] == 0
	}
	if clear {
		return nil, errNoIcon
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
