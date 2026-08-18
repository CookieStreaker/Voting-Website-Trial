"use client";

import { useState, useEffect, useRef } from "react";
import { Activity, Users, Zap, Clock } from "lucide-react";
import LiveTallyChart from "@/components/LiveTallyChart";
import { useSSE } from "@/hooks/useSSE";
import {
  getElections,
  getTally,
  type Election,
  type TallyUpdate,
} from "@/lib/api";

/**
 * Admin Dashboard — Election Control & Live Stream.
 * Displays SSE-driven live tally bars, throughput TPS counter,
 * and active voter statistics.
 */
export default function AdminPage() {
  const [elections, setElections] = useState<Election[]>([]);
  const [selectedElection, setSelectedElection] = useState<string>("");
  const [initialTally, setInitialTally] = useState<TallyUpdate | null>(null);

  // TPS (Throughput) tracking.
  const [tps, setTps] = useState(0);
  const prevVoteCountRef = useRef(0);
  const tpsIntervalRef = useRef<NodeJS.Timeout | null>(null);

  // SSE connection for real-time tally updates.
  const sseUrl = selectedElection
    ? `/api/v1/stream/tally/${selectedElection}`
    : null;
  const { data: sseTally, isConnected } = useSSE<TallyUpdate>(sseUrl, "tally");

  // Use SSE data if available, otherwise fall back to initial HTTP fetch.
  const tally = sseTally || initialTally;

  // Load elections on mount.
  useEffect(() => {
    getElections()
      .then((data) => {
        setElections(data);
        if (data.length > 0) {
          setSelectedElection(data[0].id);
        }
      })
      .catch(console.error);
  }, []);

  // Fetch initial tally when election changes.
  useEffect(() => {
    if (!selectedElection) return;
    getTally(selectedElection)
      .then(setInitialTally)
      .catch(console.error);
  }, [selectedElection]);

  // TPS calculation: track vote count changes per second.
  useEffect(() => {
    tpsIntervalRef.current = setInterval(() => {
      if (tally) {
        const currentCount = tally.total_votes;
        const diff = currentCount - prevVoteCountRef.current;
        setTps(Math.max(0, diff));
        prevVoteCountRef.current = currentCount;
      }
    }, 1000);

    return () => {
      if (tpsIntervalRef.current) clearInterval(tpsIntervalRef.current);
    };
  }, [tally]);

  return (
    <div className="space-y-8">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div className="space-y-1">
          <h1 className="text-3xl font-bold text-zinc-100">
            Election Control Center
          </h1>
          <p className="text-zinc-400">
            Real-time vote monitoring with SSE-powered live streaming.
          </p>
        </div>

        {/* Election Selector */}
        <select
          value={selectedElection}
          onChange={(e) => setSelectedElection(e.target.value)}
          className="rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-2 text-sm text-zinc-200 outline-none focus:border-emerald-500/50"
        >
          {elections.map((e) => (
            <option key={e.id} value={e.id}>
              {e.title}
            </option>
          ))}
        </select>
      </div>

      {/* Stats Grid */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          icon={<Users className="h-5 w-5" />}
          label="Total Votes"
          value={tally?.total_votes.toLocaleString() || "0"}
          color="emerald"
        />
        <StatCard
          icon={<Zap className="h-5 w-5" />}
          label="Throughput"
          value={`${tps} v/s`}
          color="amber"
        />
        <StatCard
          icon={<Activity className="h-5 w-5" />}
          label="SSE Stream"
          value={isConnected ? "Connected" : "Disconnected"}
          color={isConnected ? "emerald" : "red"}
        />
        <StatCard
          icon={<Clock className="h-5 w-5" />}
          label="Last Update"
          value={
            tally?.timestamp
              ? new Date(tally.timestamp).toLocaleTimeString()
              : "—"
          }
          color="blue"
        />
      </div>

      {/* Live Tally Chart */}
      {tally && (
        <LiveTallyChart
          candidates={tally.candidates}
          totalVotes={tally.total_votes}
        />
      )}

      {/* Candidate Detail Cards */}
      {tally && tally.candidates.length > 0 && (
        <div className="space-y-3">
          <h2 className="text-lg font-semibold text-zinc-200">
            Candidate Breakdown
          </h2>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {tally.candidates.map((candidate, i) => {
              const percentage =
                tally.total_votes > 0
                  ? ((candidate.vote_count / tally.total_votes) * 100).toFixed(1)
                  : "0.0";
              const colors = [
                "border-blue-500/30 bg-blue-500/5",
                "border-purple-500/30 bg-purple-500/5",
                "border-amber-500/30 bg-amber-500/5",
                "border-cyan-500/30 bg-cyan-500/5",
              ];

              return (
                <div
                  key={candidate.id}
                  className={`rounded-xl border p-5 ${colors[i % colors.length]} transition-all`}
                >
                  <div className="flex items-center justify-between mb-3">
                    <div>
                      <h3 className="text-base font-semibold text-zinc-100">
                        {candidate.name}
                      </h3>
                      <span className="text-xs text-zinc-500">
                        {candidate.party}
                      </span>
                    </div>
                    <div className="text-right">
                      <div className="text-2xl font-bold font-mono text-zinc-100">
                        {candidate.vote_count.toLocaleString()}
                      </div>
                      <div className="text-xs text-zinc-500">
                        {percentage}%
                      </div>
                    </div>
                  </div>
                  <div className="h-2 overflow-hidden rounded-full bg-zinc-800">
                    <div
                      className="h-full rounded-full bg-gradient-to-r from-emerald-500 to-emerald-400 transition-all duration-700"
                      style={{
                        width: `${parseFloat(percentage)}%`,
                        minWidth:
                          candidate.vote_count > 0 ? "4px" : "0px",
                      }}
                    />
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
}

/** Stat card for the metrics grid. */
function StatCard({
  icon,
  label,
  value,
  color,
}: {
  icon: React.ReactNode;
  label: string;
  value: string;
  color: string;
}) {
  const colorMap: Record<string, string> = {
    emerald: "bg-emerald-500/10 border-emerald-500/20 text-emerald-400",
    amber: "bg-amber-500/10 border-amber-500/20 text-amber-400",
    blue: "bg-blue-500/10 border-blue-500/20 text-blue-400",
    red: "bg-red-500/10 border-red-500/20 text-red-400",
  };

  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/50 p-4">
      <div className="flex items-center gap-3">
        <div
          className={`flex h-10 w-10 items-center justify-center rounded-lg border ${colorMap[color]}`}
        >
          {icon}
        </div>
        <div>
          <div className="text-xs font-medium text-zinc-500">{label}</div>
          <div className="text-lg font-bold text-zinc-100">{value}</div>
        </div>
      </div>
    </div>
  );
}
