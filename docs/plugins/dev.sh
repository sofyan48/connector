#!/bin/bash
go build
# Run the Go program with the specified arguments
./docs.exe -m=build

echo "Running docs in development mode..."
./docs.exe

# The doc should always be ready to push to release branch
