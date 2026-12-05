#!/bin/sh
set -eu
umask 077
exec ./smartlight-agl --config config.json carplay --state-dir data/requests --recover-state
