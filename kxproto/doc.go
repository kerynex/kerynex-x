// Package kxproto provides proto-related utilities for the Kerynex ecosystem.
// Shared by both server (kerynex-server) and client (kerynex-x/client).
//
// Capabilities:
//   - Sensitive field redaction (proto reflection, scanned once at startup)
//   - ProtoJSON lazy zap field (zero-cost when log level is disabled)
//   - Connect RPC logging interceptor (client and server side)
package kxproto
