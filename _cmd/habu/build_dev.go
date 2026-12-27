//go:build !production

package main

// isDev は、wails3 dev で動かしているか。wails3 build だけが -tags production を付ける。
const isDev = true
