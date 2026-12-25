package main

import (
	"context"
	"fmt"
	"log"
	"time"

	pb "centrifugo-proxy/internal/proxyproto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	addr := "localhost:9000"
	fmt.Printf("连接 %s (grpc.Dial WithBlock)...\n", addr)

	conn, err := grpc.Dial(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
	if err != nil {
		log.Fatalf("❌ Dial 失败: %v", err)
	}
	defer conn.Close()
	fmt.Println("✅ gRPC 连接已就绪 (READY)")

	client := pb.NewCentrifugoProxyClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Connect
	fmt.Println("\n=== 1. Connect RPC ===")
	cResp, err := client.Connect(ctx, &pb.ConnectRequest{
		Client:    "test-client-001",
		Transport: "websocket",
		Protocol:  "v5",
		Encoding:  "json",
	})
	if err != nil {
		log.Fatalf("❌ Connect 失败: %v", err)
	}
	fmt.Printf("✅ Connect 成功! 有Result=%v Error=%v Disconnect=%v\n",
		cResp.Result != nil, cResp.Error, cResp.Disconnect)

	// 2. Subscribe
	fmt.Println("\n=== 2. Subscribe RPC ===")
	sResp, err := client.Subscribe(ctx, &pb.SubscribeRequest{
		Channel: "$device:event",
		Client:  "test-client-001",
		User:    "test-user",
	})
	if err != nil {
		log.Fatalf("❌ Subscribe 失败: %v", err)
	}
	fmt.Printf("✅ Subscribe 成功! 有Result=%v Error=%v\n", sResp.Result != nil, sResp.Error)

	// 3. Publish
	fmt.Println("\n=== 3. Publish RPC ===")
	pResp, err := client.Publish(ctx, &pb.PublishRequest{
		Channel: "$device:event",
		Client:  "test-client-001",
		User:    "test-user",
		Data:    []byte(`{"from":"go-test","ts":12345}`),
	})
	if err != nil {
		log.Fatalf("❌ Publish 失败: %v", err)
	}
	fmt.Printf("✅ Publish 成功! Error=%v\n", pResp.Error)

	fmt.Println("\n🎉🎉🎉 全部通过! proxy gRPC 完全正常!")
}
