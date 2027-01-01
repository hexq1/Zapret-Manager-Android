package main

import (
    "context"
    "fmt"
    "net"
    "os"
    "time"
)

func main() {
    ctx, cancel := context.WithTimeout(
        context.Background(), 8*time.Second,
    )
    defer cancel()

    resolver := &net.Resolver{
        PreferGo: true,
        Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
            fmt.Printf("DNS transport: %s\n", network)
            return (&net.Dialer{}).DialContext(
                ctx, network, "1.1.1.1:53",
            )
        },
    }

    start := time.Now()

    addresses, err := resolver.LookupIP(ctx, "ip4", "example.com")
    if err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }

    if len(addresses) == 0 {
        os.Exit(1)
    }

    fmt.Printf("DNS answers: %v\n", addresses)
    fmt.Printf("Latency: %s\n", time.Since(start))
    fmt.Println("PASS: DNS resolution")
}
