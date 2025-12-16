#define _GNU_SOURCE
#include <sys/types.h>
#include <sys/socket.h>
#include <netdb.h>
#include <dlfcn.h>
#include <string.h>
#include <stdio.h>
#include <stdlib.h>
#include <arpa/inet.h>
#include <unistd.h>

typedef int (*getaddrinfo_t)(const char *node, const char *service,
                             const struct addrinfo *hints,
                             struct addrinfo **res);

static getaddrinfo_t original_getaddrinfo = NULL;

int getaddrinfo(const char *node, const char *service,
                const struct addrinfo *hints,
                struct addrinfo **res) {
    if (!original_getaddrinfo) {
        original_getaddrinfo = (getaddrinfo_t)dlsym(RTLD_NEXT, "getaddrinfo");
    }

    char msg[256];
    snprintf(msg, sizeof(msg), "SHIM: getaddrinfo node=%s service=%s\n", node ? node : "NULL", service ? service : "NULL");
    write(2, msg, strlen(msg));

    if (node == NULL || strcmp(node, "localhost") == 0 || strcmp(node, "127.0.0.1") == 0) {
        return original_getaddrinfo("127.0.0.1", service, hints, res);
    }

    // If the node string contains "127.0.0.1" (e.g. it's a URL like "http://127.0.0.1:12345..."),
    // force it to resolve to 127.0.0.1. This works around the binary passing a full URL to getaddrinfo.
    if (strstr(node, "127.0.0.1")) {
        char log[256];
        snprintf(log, sizeof(log), "SHIM: Redirecting URL-like node '%s' to 127.0.0.1:12345\n", node);
        write(2, log, strlen(log));
        // Force port 12345 because the binary might be passing "80" as service due to bad parsing
        return original_getaddrinfo("127.0.0.1", "12345", hints, res);
    }

    struct sockaddr_in sa;
    if (inet_pton(AF_INET, node, &(sa.sin_addr)) == 1) {
         return original_getaddrinfo(node, service, hints, res);
    }

    snprintf(msg, sizeof(msg), "SHIM: Blocking lookup for %s\n", node);
    write(2, msg, strlen(msg));
    return EAI_FAIL;
}
