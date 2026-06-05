module github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch

go 1.25.0

require (
	github.com/BrianChou-git/projects-monorepo/packages/httpclient v0.0.0-00010101000000-000000000000
	github.com/joho/godotenv v1.5.1
	github.com/kelseyhightower/envconfig v1.4.0
	golang.org/x/time v0.15.0
)

require github.com/sethvargo/go-retry v0.3.0 // indirect

replace github.com/BrianChou-git/projects-monorepo/packages/httpclient => ../../packages/httpclient
