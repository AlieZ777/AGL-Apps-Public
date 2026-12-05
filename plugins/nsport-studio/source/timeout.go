// Local, bounded launcher timeout for N-SPORT preview. Does not target the HMI JVM.
package main

import (
 "context"
 "errors"
 "fmt"
 "os"
 "os/exec"
 "os/signal"
 "strconv"
 "syscall"
 "time"
)
func run() int {
 if len(os.Args)<3 { fmt.Fprintln(os.Stderr,"Usage: timeout SECONDS COMMAND [ARG ...]"); return 125 }
 n,err:=strconv.Atoi(os.Args[1]); if err!=nil || n<1 || n>600 {fmt.Fprintln(os.Stderr,"Invalid timeout (1..600 seconds)");return 125}
 parent,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM,syscall.SIGHUP);defer stop()
 ctx,cancel:=context.WithTimeout(parent,time.Duration(n)*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,os.Args[2],os.Args[3:]...)
 cmd.Stdin=os.Stdin;cmd.Stdout=os.Stdout;cmd.Stderr=os.Stderr
 err=cmd.Run()
 if err==nil{return 0}
 if errors.Is(ctx.Err(),context.DeadlineExceeded){fmt.Fprintln(os.Stderr,"Launcher timed out; only the launched process was stopped");return 124}
 if parent.Err()!=nil{return 130}
 var e *exec.ExitError
 if errors.As(err,&e){if code:=e.ExitCode();code>=0{return code};if s,ok:=e.Sys().(syscall.WaitStatus);ok&&s.Signaled(){return 128+int(s.Signal())};return 125}
 fmt.Fprintln(os.Stderr,err);if errors.Is(err,exec.ErrNotFound)||errors.Is(err,os.ErrNotExist){return 127};return 126
}
func main(){os.Exit(run())}
