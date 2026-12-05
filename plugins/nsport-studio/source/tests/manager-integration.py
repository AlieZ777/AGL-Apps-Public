import os, subprocess, tempfile, pathlib, time, json, signal
with tempfile.TemporaryDirectory() as d:
 p=pathlib.Path(d); (p/'tmp').mkdir(); config=p/'config.json'; trace=p/'trace'
 def put(value):
  q=p/'new';q.write_text(json.dumps({'nativeui':value}));q.replace(config)
 def waitfor(check, sec=6):
  end=time.monotonic()+sec
  while time.monotonic()<end:
   if check():return
   time.sleep(.07)
  raise AssertionError('timed out: '+str(trace.read_text() if trace.exists() else 'no trace'))
 def lines():return trace.read_text().splitlines() if trace.exists() else []
 (p/'nsport-studio').write_text('#!/bin/sh\ntrap "exit 0" TERM INT\nwhile :; do sleep 0.2; done\n');(p/'nsport-studio').chmod(0o755)
 (p/'native-control.sh').write_text('#!/bin/sh\nprintf "%s:%s:%s\\n" "$1" "${NSPORT_BACKEND_PID:-}" "${NSPORT_BACKEND_START:-}" >> "$TRACE"\nif [ "$1" = start ]; then [ "$2" = PARKED ] && [ -r /proc/$NSPORT_BACKEND_PID/stat ] || exit 1; fi\n');(p/'native-control.sh').chmod(0o755)
 put(True);env=dict(os.environ,PLUGIN_ID='nsport-studio',PLUGIN_DIR=d,PLUGIN_TMP_DIR=str(p/'tmp'),PLUGIN_CONFIG=str(config),TRACE=str(trace));proc=subprocess.Popen(['/tmp/ns100/manager-host'],env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
 try:
  waitfor(lambda:len(lines())>=1);time.sleep(.85);assert not any(x.startswith('start:') for x in lines());print('PASS saved enabled config does not attach')
  put(False);waitfor(lambda:len(lines())>=2);put(True);waitfor(lambda:any(x.startswith('start:') for x in lines()));assert len([x for x in lines() if x.startswith('start:')])==1;print('PASS explicit rising edge launches exactly one owned session')
  waitfor(lambda:(p/'tmp/native.status').read_text().strip()=='REGISTERED');print('PASS registered status only after helper success')
  put(False);waitfor(lambda:(p/'tmp/native.status').read_text().strip()=='OFF');print('PASS falling edge removes native session')
  put(True);waitfor(lambda:len([x for x in lines() if x.startswith('start:')])==2);proc.send_signal(signal.SIGTERM);assert proc.wait(timeout=8)==0;assert lines()[-1].startswith('stop:');print('PASS supervisor termination cleans session')
 finally:
  if proc.poll() is None:proc.kill();proc.wait()
