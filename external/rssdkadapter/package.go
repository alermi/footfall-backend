//go:build !norssdk

package rssdkadapter

// #cgo CFLAGS: -I${SRCDIR}/bin
// #cgo LDFLAGS: -L${SRCDIR}/bin -lRSSDKWrapper -lRSPlay -lRSNet -lRSP2PLibrary -lTUTKGlobalAPIs -lRDTAPIs -lIOTCAPIs
import "C"
