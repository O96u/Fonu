//go:build !linux

package backup

// Non-Linux deployments retain bounded archive sizes and filesystem write errors.
func checkRestoreSpace(_ string,_ int64)error{return nil}
