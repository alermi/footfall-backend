//go:build norssdk

package testutils

// Without the SDK, the worker can't log in to a camera, so a camera test could only fail.
const hasCameraSDK = false
