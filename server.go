package gameserver

import (
	"net"
	"net/http"
	"log"
	"io"
	"encoding/json"
	"fmt"
	"sync"
	"container/list"
	"github.com/gorilla/websocket"
	"strings"
	"database/sql"
)

// Websocket context for custom execute handlers
type WSCtx struct {
	W http.ResponseWriter
	R *http.Request
	Db *sql.DB
}

type ExecuteFunc func(*Client, *Server, Msg, WSCtx) error

const (
	PORT = ":7280"
	maxLobbies = 10
)

var (
	newline = []byte("\n")
)

type Msg struct {
	StatusCode int
	Msg string
	Body map[string]interface{}
}

// Default status code 200
func MakeResponse(msg Msg) Msg {
	return Msg{
		Msg: msg.Msg,
		StatusCode: 200,
		Body: make(map[string]interface{}),
	}
}

func CheckNumber(msg Msg, key string, dest *int) error {
	v, ok := msg.Body[key]	
	if !ok {
		return LobbyErr{fmt.Sprintf("Key %s not in body", key)} 
	}
	value, ok := v.(int)
	if !ok {
		v, ok := v.(float64)
		if !ok {
			return LobbyErr{fmt.Sprintf("Key %s not a number", key)}
		}
		value = int(v)
	}
	*dest = value
	return nil
}

// not for numbers
func CheckBody[T any](msg Msg, key string, dest *T) error {
	v, ok := msg.Body[key]	
	if !ok {
		return LobbyErr{fmt.Sprintf("Key %s not in body", key)} 
	}
	value, ok := v.(T)
	if !ok {
		return LobbyErr{fmt.Sprintf("Nonnumber Key %s incorrect type", key)}
	}
	*dest = value
	return nil
}

func (m *Msg) Error(e string) {
	m.StatusCode = 400
	if m.Body == nil {
		m.Body = map[string]interface{}{}
	}
	m.Body["error"] = e
}

func (m Msg) Err(e error) Msg {
	return m.ErrS(e.Error())
}

func (m Msg) ErrS(e string) Msg {
	m.Error(e)
	return m
}

func (m Msg) Success() Msg {
	m.StatusCode = 200
	return m
}

func (m Msg) String() string {
	s := fmt.Sprintf("- StatusCode: %d\n- Msg: %s\n- Body:\n", 
		m.StatusCode, m.Msg)
	for k, v := range m.Body {
		s += fmt.Sprintf("\t- %s: %v\n", k, v)
	}
	return s
}

type Client struct {
	con conn
	Conn net.Conn
	Name string
	Lobby *Lobby
}

func SendToTCP(msg Msg, con net.Conn) error {
	msgBytes, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = con.Write(msgBytes)
	if err != nil {
		return err
	}
	con.Write([]byte("\n"))
	return nil
}

func SendToClient(msg Msg, client *Client) error {
	msgBytes, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	if err = client.con.write(msgBytes); err != nil {
		return err
	}
	
	if err = client.con.send(); err != nil {
		return err
	}
	return nil
}

type Server struct {
	lobbies *list.List
	clients []Client
	idleClients map[*Client]bool
	lock sync.RWMutex
}

func InitServer() *Server {
	return &Server{
		lobbies: list.New(), //make(map[int]*Lobby),
		idleClients: make(map[*Client]bool),
	}
}

func (c *Client) disconnect(server *Server) {
	c.con.close()
	if c.Conn != nil {
		c.Conn.Close()
	}	
	println("disconnect")
	server.leaveLobby(c)
}

func HandleNetClient(conn net.Conn, server *Server, execute ExecuteFunc) {
	c := Client{ con: &tcpCon{conn: conn} }
	HandleClient(&c, server, execute, WSCtx{})
}

func HandleWSClient(conn *websocket.Conn, server *Server, execute ExecuteFunc, wctx WSCtx) {
	c := Client{ con: &wsCon{conn: conn} }
	HandleClient(&c, server, execute, wctx)
}

func HandleClient(client *Client, server *Server, execute ExecuteFunc, wsctx WSCtx) {
	defer client.disconnect(server)

	log.Printf("Client joined") // todo ip?

	client.con.init()

	msg := Msg{
		Msg: "Welcome client",
		Body: map[string]interface{}{ },
	}

	SendToClient(msg, client)

	server.lock.Lock()
	server.idleClients[client] = true
	log.Printf("%v", server.idleClients)
	server.lock.Unlock()

	for {
		buf, err := client.con.read()
		if err == io.EOF || err != nil && strings.Contains(err.Error(), "websocket: close 1001") {
			log.Printf("Client disconnected")
			break
		}
		if err != nil {
			break
		}
		var msg Msg
		err = json.Unmarshal(buf, &msg)
		if err != nil {
			log.Printf("%s", buf)
			log.Printf("Error in unmarshaling Msg/Body: %s", err)
			continue
		}
		log.Printf("Client wrote \n%s", msg)
		execute(client, server, msg, wsctx)
	}
}
