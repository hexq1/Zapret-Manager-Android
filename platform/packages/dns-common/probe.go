package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Only explicit user action can query the running local resolver. A successful
// answer can come from its cache and does not prove upstream connectivity.
func probe(ctx context.Context, network, endpoint string) string {
	var id [2]byte
	if _, e := rand.Read(id[:]); e != nil {
		return "Ошибка проверки"
	}
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.org."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
	q := dnsmessage.Message{Header: dnsmessage.Header{ID: binary.BigEndian.Uint16(id[:]), RecursionDesired: true}, Questions: []dnsmessage.Question{question}}
	raw, err := q.Pack()
	if err != nil {
		return "Ошибка запроса"
	}
	socket, err := new(net.Dialer).DialContext(ctx, network, endpoint)
	if err != nil {
		return "Нет подключения"
	}
	defer socket.Close()
	if deadline, ok := ctx.Deadline(); ok {
		socket.SetDeadline(deadline)
	}
	if network == "tcp" {
		raw = append(binary.BigEndian.AppendUint16(nil, uint16(len(raw))), raw...)
	}
	if _, err = socket.Write(raw); err != nil {
		return "Ошибка отправки"
	}
	buf := make([]byte, 4096)
	if network == "tcp" {
		if _, err = io.ReadFull(socket, buf[:2]); err != nil {
			return "Нет ответа"
		}
		size := int(binary.BigEndian.Uint16(buf))
		if size > len(buf) {
			return "Слишком длинный ответ"
		}
		buf = buf[:size]
		_, err = io.ReadFull(socket, buf)
	} else {
		var n int
		n, err = socket.Read(buf)
		buf = buf[:n]
	}
	if err != nil {
		return "Нет ответа"
	}
	var reply dnsmessage.Message
	if reply.Unpack(buf) != nil || !reply.Response || reply.ID != q.ID || reply.OpCode != 0 || reply.Truncated ||
		len(reply.Questions) != 1 || reply.Questions[0] != question {
		return "Некорректный ответ"
	}
	if reply.RCode != dnsmessage.RCodeSuccess {
		switch reply.RCode {
		case dnsmessage.RCodeServerFailure:
			return "Ошибка сервера (SERVFAIL)"
		case dnsmessage.RCodeNameError:
			return "Имя не найдено (NXDOMAIN)"
		case dnsmessage.RCodeRefused:
			return "Запрос отклонён (REFUSED)"
		}
		return "Ошибка DNS"
	}
	for _, answer := range reply.Answers {
		if answer.Header.Type == question.Type && answer.Header.Class == question.Class && answer.Header.Name == question.Name {
			return "Получен IPv4-адрес"
		}
	}
	return "Нет записи A"
}

type probeResult struct{ Network, Status string }

func checkListeners() result {
	if run("status", "") != 0 {
		return fail("Сначала запустите пакет")
	}
	port := "5354"
	if tool == "doh" {
		port = "5053"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	rows := make([]probeResult, 4)
	for i, host := range []string{"127.0.0.1", "::1"} {
		for j, network := range []string{"udp", "tcp"} {
			wg.Go(func() {
				name := []string{"IPv4", "IPv6"}[i] + " · " + []string{"UDP", "TCP"}[j]
				rows[2*i+j] = probeResult{name, probe(ctx, network, net.JoinHostPort(host, port))}
			})
		}
	}
	wg.Wait()
	return result{"checks": rows}
}
