# Minimal smoke Dockerfile for CI smoke test
FROM alpine:3.19
RUN echo "smoke test" > /smoke.txt
CMD ["/bin/cat", "/smoke.txt"]
