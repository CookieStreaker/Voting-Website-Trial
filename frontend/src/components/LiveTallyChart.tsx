"use client";

import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
  Cell,
} from "recharts";
import type { CandidateTally } from "@/lib/api";

interface LiveTallyChartProps {
  candidates: CandidateTally[];
  totalVotes: number;
}

/** Color palette for candidate bars — vibrant, distinguishable colors. */
const COLORS = [
  "#3b82f6", // blue
  "#a855f7", // purple
  "#f59e0b", // amber
  "#ef4444", // red
  "#06b6d4", // cyan
  "#ec4899", // pink
  "#84cc16", // lime
  "#f97316", // orange
];

/**
 * LiveTallyChart renders an animated bar chart showing real-time vote counts
 * per candidate. Designed for the admin dashboard with dark theme styling.
 */
export default function LiveTallyChart({
  candidates,
  totalVotes,
}: LiveTallyChartProps) {
  const chartData = candidates.map((c, i) => ({
    name: c.name,
    votes: c.vote_count,
    party: c.party,
    color: COLORS[i % COLORS.length],
    percentage: totalVotes > 0 ? ((c.vote_count / totalVotes) * 100).toFixed(1) : "0.0",
  }));

  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/50 p-6">
      <div className="mb-6 flex items-center justify-between">
        <h2 className="text-lg font-semibold text-zinc-100">Live Vote Tally</h2>
        <div className="flex items-center gap-2 rounded-full bg-zinc-800 px-3 py-1">
          <span className="relative flex h-2 w-2">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
            <span className="relative inline-flex h-2 w-2 rounded-full bg-emerald-500" />
          </span>
          <span className="text-xs font-medium text-zinc-400">
            {totalVotes.toLocaleString()} total votes
          </span>
        </div>
      </div>

      {/* Recharts Bar Chart */}
      <div className="h-64">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={chartData} layout="vertical" margin={{ left: 20, right: 30 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="#27272a" horizontal={false} />
            <XAxis type="number" stroke="#52525b" tick={{ fill: "#71717a", fontSize: 12 }} />
            <YAxis
              dataKey="name"
              type="category"
              stroke="#52525b"
              tick={{ fill: "#a1a1aa", fontSize: 13, fontWeight: 500 }}
              width={120}
            />
            <Tooltip
              contentStyle={{
                backgroundColor: "#18181b",
                border: "1px solid #3f3f46",
                borderRadius: "8px",
                color: "#e4e4e7",
                fontSize: "13px",
              }}
              formatter={(value: number, _name: string, props: { payload: { percentage: string } }) => [
                `${value.toLocaleString()} votes (${props.payload.percentage}%)`,
                "Votes",
              ]}
            />
            <Bar dataKey="votes" radius={[0, 6, 6, 0]} animationDuration={500}>
              {chartData.map((entry, index) => (
                <Cell key={`cell-${index}`} fill={entry.color} />
              ))}
            </Bar>
          </BarChart>
        </ResponsiveContainer>
      </div>

      {/* Progress Bars (redundant visual for emphasis) */}
      <div className="mt-6 space-y-3">
        {chartData.map((c, i) => (
          <div key={i} className="space-y-1">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <div
                  className="h-3 w-3 rounded-sm"
                  style={{ backgroundColor: c.color }}
                />
                <span className="text-sm font-medium text-zinc-300">
                  {c.name}
                </span>
                <span className="text-xs text-zinc-600">({c.party})</span>
              </div>
              <span className="font-mono text-sm font-bold text-zinc-200">
                {c.votes.toLocaleString()}
                <span className="ml-1 text-xs font-normal text-zinc-500">
                  ({c.percentage}%)
                </span>
              </span>
            </div>
            <div className="h-2 overflow-hidden rounded-full bg-zinc-800">
              <div
                className="h-full rounded-full transition-all duration-700 ease-out"
                style={{
                  width: `${parseFloat(c.percentage)}%`,
                  backgroundColor: c.color,
                  minWidth: c.votes > 0 ? "4px" : "0px",
                }}
              />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
