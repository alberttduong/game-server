package gameserver

import "log"

func ReceiveChatCommands(client *Client, server *Server, msg Msg) (executed bool) {
	executed = true
	response := MakeResponse(msg)

	switch msg.Msg {
	case "chat send":
		if client.Lobby == nil {
			response.Error("Client can't use chat, not in lobby")
			break
		}

		var chatMsg, name string
		err := CheckBody(msg, "msg", &chatMsg)
		if err != nil {
			response.Err(err)
			break
		}

		err = CheckBody(msg, "name", &name)
		if err != nil {
			name = ""
		}

		msgToSend := Msg{
			Msg: "chat newmsg",
			Body: map[string]interface{}{
				"name": name,
				"msg": chatMsg,
			},
		}
		client.Lobby.Broadcast(msgToSend)
	default:
		return false
	}

	log.Println("Received and responded to chat command")
	SendToClient(response, client)
	return executed
}
