#!/bin/sh
# A stand-in for the binary under test, used by the harness self-tests.
case "$1" in
  echo) shift; printf '%s' "$*" ;;
  stdin) cat ;;
  getenv) printenv "$2" ;;
  pwd) pwd ;;
  catfile) cat "$2" ;;
  write) printf '%s' "$3" > "$2" ;;
  copy) cat "$2" > "$3" ;;
  json) printf '{"id":"item-42","n":3,"nested":{"list":[1,"two",true]},"none":null}\n' ;;
  jsonarr) printf '[{"id":"a","name":"A","tags":["x","y"]},{"id":"b","name":"B","tags":[]}]\n' ;;
  size) printf '{"size":%d}\n' "$(wc -c < "$2")" ;;
  twodocs) printf '{}\n{}\n' ;;
  init)
    if [ -e "$MYDATA_HOME/store" ]; then
      printf '{"error":{"code":"already_initialised","message":"exists"}}\n'; exit 3
    fi
    touch "$MYDATA_HOME/store" ;;
  status)
    if [ -e "$MYDATA_HOME/store" ]; then printf '{"items":0}\n'; else echo "not initialised" >&2; exit 1; fi ;;
  exit) exit "$2" ;;
  sleep) sleep "$2" ;;
  *) echo "unknown command" >&2; exit 64 ;;
esac
