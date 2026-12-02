# Go course

Each `hw-XX` directory contains that homework's version of the application.
The root Makefile and Compose file run **homework 12**. From the repository root:

```sh
cp .env.example .env
make migrate-up
make compose-up
curl http://localhost:8080/ready
```

See the [homework 12 guide](hw-12/README.md) for configuration, protobuf
generation, builds, tests, and HTTP examples. Use `make compose-down` to stop.
