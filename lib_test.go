package gameserver  
import (
	"testing"
	"net"
	"log"
	"fmt"
	"io"
	//"os"
)

// run go test

func TestCheckBody(t *testing.T) {
	msg := Msg{Body: map[string]interface{}{
			"int": 234,
			"badint": "bad",
			"string": "yo",
			"badstring": 23,
		}}
	
	var f float64 = 2
	msg.Body["f64"] = f

	var myint int	
	var mystr string

	type Case struct {
		destInt *int
		destStr *string
		key string
	}
	tests := map[Case]bool{
		{destInt: &myint, key: "int"}: true,
		{destStr: &mystr, key: "string"}: true,
		{destInt: &myint, key: "badint"}: false,
		{destStr: &mystr, key: "badstring"}: false,
		{destStr: &mystr, key: "nostring"}: false,
		{destInt: &myint, key: "f64"}: true,
	}

	for c, success := range tests {
		var err error 
		if c.destInt != nil {
			err = CheckNumber(msg, c.key, c.destInt)
		} else if c.destStr != nil {
			err = CheckBody(msg, c.key, c.destStr)
		}
		if err == nil && !success || 
			err != nil && success {
			t.Errorf("Expected %v got %v for case %v", success, err , c)
		}
		if err == nil && c.destInt != nil && *c.destInt == 0 {
			t.Errorf("Expected destination to change, but got 0")
		}
	}
}

var (
	SERVER_IP = net.IPv4(127, 0, 0, 1)
)

func startTestClient(serverMsg chan<- Msg) net.Conn {
	serverCon, serverErr := net.Dial("tcp", fmt.Sprintf("%v%s", SERVER_IP, PORT))
	if serverErr == nil {
		go StartClient(serverCon, serverMsg)
		return serverCon
	}
	log.Fatalf("Failed to connect %v", serverErr)
	return nil
}

type testClient struct {
	id int
	sent chan Msg
	inbox chan Msg
	receivedMsgs int
	expectedInbox []Msg
	con net.Conn
}

func newTestClient(id int, expInbox []Msg) testClient {
	return testClient{
		id, 
		make(chan Msg), 
		make(chan Msg), 
		0, 
		expInbox, 
		nil,
	}
}

func setupServer() net.Listener {
	serverListener, err := net.Listen("tcp", PORT) 
	if err != nil {
		log.Fatalf("Error: %s", err)
	}

	server := InitServer()

	go func () { 
		for {
			client, err := serverListener.Accept()
			if err != nil {
				log.Printf("Error: %s", err)
				break
			}

			exec := func(c *Client, s *Server, m Msg, w WSCtx) error {
				if !ReceiveLobbyCommands(c,s,m) {
					m.ErrS("Command failed to execute")
				}
				return nil
			}
			go HandleNetClient(client, server, 	exec)
		}
	}()

	return serverListener
}

type compMsg func (Msg, Msg)

func setupClients(NumClients int, expInboxes [][]Msg, clientFinished chan<- bool, t *testing.T) []testClient {
	clients := make([]testClient, NumClients)
	if len(expInboxes) != NumClients {
		panic("Number of expected inboxes and clients don't match")
	}

	for i := range(NumClients) {
		c := newTestClient(i+1, expInboxes[i])
		c.con = startTestClient(c.inbox)

		// Receive welcome message
		<-c.inbox
		clients[i] = c
	}

	go func () {
		for i := range(clients) {
			go func() {
				for {
					client := clients[i]
					select {
					case msg := <-client.sent:
						SendToTCP(msg, client.con)
					case cm := <-client.inbox:
						if client.receivedMsgs >= len(client.expectedInbox) {
							log.Fatalf("Got more msgs than expected")
						}

						expMsg := client.expectedInbox[client.receivedMsgs].Msg
						expBody := client.expectedInbox[client.receivedMsgs].Body
						errorHeader := fmt.Sprintf("Client %d inbox[%d]: ", client.id, client.receivedMsgs)

						if cm.Msg != expMsg {
							t.Fatalf("%sExpected msg '%s', got '%s'", 
								errorHeader,
								expMsg, 
								cm.Msg)
						}

						for k,v := range expBody {
							av, ok := cm.Body[k]
							if !ok {
								t.Errorf("%sExpected key '%s', got none", errorHeader, k)
							}

							if av != v {
								t.Errorf("%sExpected Body[%s] to be %v, got %v", errorHeader, k, v, av)
							}
						}

						fmt.Printf("Client%d Inbox[%d] Passed\n", client.id, client.receivedMsgs)

						client.receivedMsgs += 1

						if client.receivedMsgs == len(client.expectedInbox) {
							clientFinished <- true
						}

						clients[i] = client
					}
				}
			}()
		}
	}()
	return clients
}

func TestChangeNames(t *testing.T) {
	log.SetOutput(io.Discard)
	
	s := setupServer()
	const NumClients = 2
	clientFinished := make(chan bool, NumClients)
	defer func () {
		for range NumClients { <-clientFinished }
		s.Close()
	}()

	expInboxes := [][]Msg{
		[]Msg{
			{Msg: "change name", StatusCode: 200},
			{Msg: "get name", StatusCode: 200, Body: map[string]any{
				"name": "client1",
			}},
		},
		[]Msg{
			{Msg: "change name", StatusCode: 200},
			{Msg: "get name", StatusCode: 200, Body: map[string]any{
				"name": "client2",
			}},
		},
	}


	clients := setupClients(NumClients, expInboxes, clientFinished, t)

	clients[0].sent <- Msg{Msg: "change name", Body: map[string]any{"name": "client1"}}
	clients[0].sent <- Msg{Msg: "get name"}

	clients[1].sent <- Msg{Msg: "change name", Body: map[string]any{"name": "client2"}}
	clients[1].sent <- Msg{Msg: "get name"}

	clients[0].sent <- Msg{Msg: "end"}
	clients[1].sent <- Msg{Msg: "end"}
}
