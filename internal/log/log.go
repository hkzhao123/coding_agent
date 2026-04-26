// Package log provides file-based logging that redirects all output away from
// the terminal so it does not interfere with interactive stdin/stdout.
package log

import (
	"context"
	"fmt"
	stdlog "log"
	"os"

	"github.com/bytedance/gopkg/util/logger"
)

var levelStrs = []string{
	"[Trace] ", "[Debug] ", "[Info] ", "[Notice] ", "[Warn] ", "[Error] ", "[Fatal] ",
}

// fileLogger implements logger.Logger by delegating to a standard log.Logger.
type fileLogger struct {
	l *stdlog.Logger
}

// newFileLogger opens path for append (creating it if necessary) and returns a
// logger.Logger backed by that file.
func newFileLogger(path string) (*fileLogger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &fileLogger{l: stdlog.New(f, "", stdlog.LstdFlags|stdlog.Lshortfile|stdlog.Lmicroseconds)}, nil
}

func (fl *fileLogger) logf(lv logger.Level, format *string, v ...interface{}) {
	var msg string
	idx := int(lv)
	if idx >= 0 && idx < len(levelStrs) {
		msg = levelStrs[idx]
	} else {
		msg = fmt.Sprintf("[?%d] ", idx)
	}
	if format != nil {
		msg += fmt.Sprintf(*format, v...)
	} else {
		msg += fmt.Sprint(v...)
	}
	fl.l.Output(3, msg)
	if lv == logger.LevelFatal {
		os.Exit(1)
	}
}

func (fl *fileLogger) Trace(v ...interface{})             { fl.logf(logger.LevelTrace, nil, v...) }
func (fl *fileLogger) Debug(v ...interface{})             { fl.logf(logger.LevelDebug, nil, v...) }
func (fl *fileLogger) Info(v ...interface{})              { fl.logf(logger.LevelInfo, nil, v...) }
func (fl *fileLogger) Notice(v ...interface{})            { fl.logf(logger.LevelNotice, nil, v...) }
func (fl *fileLogger) Warn(v ...interface{})              { fl.logf(logger.LevelWarn, nil, v...) }
func (fl *fileLogger) Error(v ...interface{})             { fl.logf(logger.LevelError, nil, v...) }
func (fl *fileLogger) Fatal(v ...interface{})             { fl.logf(logger.LevelFatal, nil, v...) }
func (fl *fileLogger) Tracef(f string, v ...interface{})  { fl.logf(logger.LevelTrace, &f, v...) }
func (fl *fileLogger) Debugf(f string, v ...interface{})  { fl.logf(logger.LevelDebug, &f, v...) }
func (fl *fileLogger) Infof(f string, v ...interface{})   { fl.logf(logger.LevelInfo, &f, v...) }
func (fl *fileLogger) Noticef(f string, v ...interface{}) { fl.logf(logger.LevelNotice, &f, v...) }
func (fl *fileLogger) Warnf(f string, v ...interface{})   { fl.logf(logger.LevelWarn, &f, v...) }
func (fl *fileLogger) Errorf(f string, v ...interface{})  { fl.logf(logger.LevelError, &f, v...) }
func (fl *fileLogger) Fatalf(f string, v ...interface{})  { fl.logf(logger.LevelFatal, &f, v...) }
func (fl *fileLogger) CtxTracef(_ context.Context, f string, v ...interface{}) {
	fl.logf(logger.LevelTrace, &f, v...)
}
func (fl *fileLogger) CtxDebugf(_ context.Context, f string, v ...interface{}) {
	fl.logf(logger.LevelDebug, &f, v...)
}
func (fl *fileLogger) CtxInfof(_ context.Context, f string, v ...interface{}) {
	fl.logf(logger.LevelInfo, &f, v...)
}
func (fl *fileLogger) CtxNoticef(_ context.Context, f string, v ...interface{}) {
	fl.logf(logger.LevelNotice, &f, v...)
}
func (fl *fileLogger) CtxWarnf(_ context.Context, f string, v ...interface{}) {
	fl.logf(logger.LevelWarn, &f, v...)
}
func (fl *fileLogger) CtxErrorf(_ context.Context, f string, v ...interface{}) {
	fl.logf(logger.LevelError, &f, v...)
}
func (fl *fileLogger) CtxFatalf(_ context.Context, f string, v ...interface{}) {
	fl.logf(logger.LevelFatal, &f, v...)
}

// RedirectToFile opens path for append and replaces the global default logger
// with a file-backed instance. All subsequent logger.Info / logger.Debug calls
// will write to the file instead of stderr.
func RedirectToFile(path string) error {
	fl, err := newFileLogger(path)
	if err != nil {
		return err
	}
	logger.SetDefaultLogger(fl)
	return nil
}
