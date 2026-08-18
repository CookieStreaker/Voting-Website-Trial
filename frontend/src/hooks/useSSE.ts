"use client";

import { useEffect, useRef, useState, useCallback } from "react";

/**
 * Custom React hook for Server-Sent Events (SSE) connections.
 * Handles auto-reconnect with exponential backoff, JSON parsing,
 * and cleanup on component unmount.
 *
 * @param url - The SSE endpoint URL.
 * @param eventName - The specific event name to listen for (default: "tally").
 * @returns { data, isConnected, error } - The latest parsed data, connection status, and any error.
 */
export function useSSE<T>(url: string | null, eventName: string = "tally") {
  const [data, setData] = useState<T | null>(null);
  const [isConnected, setIsConnected] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Refs for cleanup and reconnection logic.
  const eventSourceRef = useRef<EventSource | null>(null);
  const reconnectTimeoutRef = useRef<NodeJS.Timeout | null>(null);
  const reconnectAttemptRef = useRef(0);

  const connect = useCallback(() => {
    if (!url) return;

    // Clean up any existing connection.
    if (eventSourceRef.current) {
      eventSourceRef.current.close();
    }

    const es = new EventSource(url);
    eventSourceRef.current = es;

    es.addEventListener("connected", () => {
      setIsConnected(true);
      setError(null);
      reconnectAttemptRef.current = 0;
    });

    es.addEventListener(eventName, (event: MessageEvent) => {
      try {
        const parsed = JSON.parse(event.data) as T;
        setData(parsed);
      } catch {
        console.error("[SSE] Failed to parse event data:", event.data);
      }
    });

    es.onerror = () => {
      setIsConnected(false);
      es.close();

      // Exponential backoff for reconnection: 1s, 2s, 4s, 8s, max 30s.
      const attempt = reconnectAttemptRef.current;
      const delay = Math.min(1000 * Math.pow(2, attempt), 30000);
      reconnectAttemptRef.current = attempt + 1;

      setError(`Connection lost. Reconnecting in ${delay / 1000}s...`);

      reconnectTimeoutRef.current = setTimeout(() => {
        connect();
      }, delay);
    };
  }, [url, eventName]);

  useEffect(() => {
    connect();

    // Cleanup on unmount.
    return () => {
      if (eventSourceRef.current) {
        eventSourceRef.current.close();
      }
      if (reconnectTimeoutRef.current) {
        clearTimeout(reconnectTimeoutRef.current);
      }
    };
  }, [connect]);

  return { data, isConnected, error };
}
