package backup

import (
 "context"
 "errors"
 "fmt"
 "os"
 "strings"
 "syscall"
 "testing"
)
func TestCreationFailureReportsSafeStage(t *testing.T){
 for _,tc:=range []struct{err error;stage,reason string}{
  {ErrManualLimit,"limit","manual_limit"},
  {creationStage("archive",syscall.ENOSPC),"archive","disk_full"},
  {creationStage("directory",os.ErrPermission),"directory","permission"},
  {creationStage("snapshot",context.DeadlineExceeded),"snapshot","timeout"},
  {creationStage("credentials",errors.New("secret-value-must-not-leak")),"credentials","credential_check"},
  {creationStage("gateway",fmt.Errorf("private-path: %w",os.ErrNotExist)),"gateway","missing_file"},
 }{
  stage,reason,message:=CreationFailure(tc.err)
  if stage!=tc.stage||reason!=tc.reason||message==""||strings.Contains(message,"secret-value")||strings.Contains(message,"private-path"){t.Fatalf("%s %s %q",stage,reason,message)}
 }
}
