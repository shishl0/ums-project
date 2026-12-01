#!/bin/sh
# Controls the demo on the server. It runs only on request: nothing starts it after a reboot.
#
#   deploy/demo.sh update    build the Linux binary and the image on the server (does not start it)
#   deploy/demo.sh start     start the site
#   deploy/demo.sh stop      stop the site; its containers and all demo data disappear
#   deploy/demo.sh status    show what is running
#
# The server is the ssh host in UMS_HOST. Every command stays inside ~/ums-project and uses the
# ums-project Compose project, so it cannot touch anything else on the server.
#
# Only the files named in WSP_FILES leave this computer. students/ holds real grades and
# password.txt opens them, so they are never copied: the list is a list on purpose.
set -eu

cd "$(dirname "$0")/.."
dir=ums-project
host=${UMS_HOST:?set UMS_HOST to the ssh host of the server}
WSP_FILES="catalog.json news.txt translations.json"

case "${1:-}" in
update)
	build=deploy/build
	rm -rf "$build"
	mkdir -p "$build/wsp"
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$build/project-ums" .
	cp deploy/Dockerfile deploy/docker-compose.yml "$build/"
	for file in $WSP_FILES; do
		if [ -f "data/wsp/$file" ]; then
			cp "data/wsp/$file" "$build/wsp/"
			chmod 644 "$build/wsp/$file" # the app in the container is not root
		fi
	done
	ssh "$host" "mkdir -p $dir"
	rsync -az --delete --exclude .env "$build/" "$host:$dir/"
	# .env holds the port and a random password. It is made once and never leaves the server.
	ssh "$host" "cd $dir && if [ ! -f .env ]; then
		umask 077
		printf 'UMS_PORT=32140\nDB_PASSWORD=%s\n' \$(openssl rand -hex 24) > .env
	fi && sudo docker compose build"
	;;
start)
	ssh "$host" "cd $dir && sudo docker compose up -d"
	;;
stop)
	ssh "$host" "cd $dir && sudo docker compose down"
	;;
status)
	ssh "$host" "cd $dir && sudo docker compose ps"
	;;
*)
	echo "usage: $0 update|start|stop|status" >&2
	exit 2
	;;
esac
