# Shortcuts. Everything also works without make: see README.md.
.PHONY: db run reset test psql stop

db:      ## start PostgreSQL in Docker (port 5435)
	docker compose up -d db

run: db  ## start the site on http://localhost:8090
	go run .

reset: db ## drop all tables, load the demo data again, start the site
	go run . -reset

test: db ## all tests, with the race detector
	go test -race -count=1 ./...

psql:    ## SQL console in the database
	docker exec -it project-ums-db psql -U ums -d project_ums

stop:    ## stop PostgreSQL
	docker compose stop
