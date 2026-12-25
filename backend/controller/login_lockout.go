package controller

import (
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/alfuveam/adhp/backend/internal/mail"
)

// clientIP é o IP do visitante: atrás do nginx, o que ele grava em X-Real-IP.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if peer := net.ParseIP(host); peer != nil && (peer.IsPrivate() || peer.IsLoopback()) {
		if real := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); real != nil {
			return real.String()
		}
	}
	return host
}

// notifyLoginLocked avisa o dono, sem segurar a resposta, de que erraram a senha dele até
// bloquear o login.
func notifyLoginLocked(email, name, ip string) {
	at := time.Now()
	go func() {
		if err := mail.SendLoginLocked(email, name, ip, frontendURL()+"/account/recovery", at); err != nil {
			log.Printf("aviso de login bloqueado para %s falhou: %v", email, err)
		}
	}()
}
