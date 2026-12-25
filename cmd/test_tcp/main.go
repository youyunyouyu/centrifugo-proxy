package main

import (
	"fmt"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	fmt.Println("=== 1. 纯 net.Dial TCP ===")
	conn, err := net.DialTimeout("tcp", "127.0.0.1:9000", 3*time.Second)
	if err != nil {
		fmt.Printf("❌ TCP FAIL: %v\n", err)
	} else {
		fmt.Printf("✅ TCP 连接成功! local=%s → remote=%s\n", conn.LocalAddr(), conn.RemoteAddr())
		conn.Close()
	}

	fmt.Println("\n=== 2. grpc.Dial (旧 API, WithBlock 立即连接) ===")
	gconn, err := grpc.Dial(
		"127.0.0.1:9000",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
		grpc.WithTimeout(3*time.Second),
	)
	if err != nil {
		fmt.Printf("❌ grpc.Dial FAIL: %v\n", err)
	} else {
		fmt.Printf("✅ grpc.Dial 成功! state=%v\n", gconn.GetState())
		gconn.Close()
	}
}
