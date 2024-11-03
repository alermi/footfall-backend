package udpserver

import (
	"log"
	"net"
)

func StartServer(address string) {
	pc, err := net.ListenPacket("udp", address)
	if err != nil {
		log.Fatal(err)
	}
	defer pc.Close()

	for {
		// TODO: Consider length of buffer
		buf := make([]byte, 1024)
		log.Println("Calling ReadFrom")
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			log.Panicln(err)
			//TODO: Handle panic
			continue
		}
		log.Println("Started new goroutine")
		go serve(pc, addr, buf[:n])
	}
}

func serve(pc net.PacketConn, addr net.Addr, buf []byte) {
	log.Println("Calling serve")
	log.Println("Received: ", string(buf))
	log.Println("Addr: ", addr.String())

	// Parse the buffer
	data, err := ParseBuffer(buf)
	if err != nil {
		log.Printf("Error parsing JSON: %v", err)
		return
	}

	// Process the parsed data
	log.Printf("Parsed Data: %+v", data)

	// Respond to the client (optional)
	response := []byte("Message received")
	pc.WriteTo(response, addr)
}
