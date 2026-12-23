#!/bin/sh
set -eu
profile=${1:-web}
case "$profile" in web|desktop) ;; *) echo "usage: $0 [web|desktop]" >&2; exit 2 ;; esac
package=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd -P)
exec dsh plugin --profile "$profile" add "$package"
