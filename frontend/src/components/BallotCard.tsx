"use client";

import { User, CheckCircle } from "lucide-react";
import type { Candidate } from "@/lib/api";

interface BallotCardProps {
  candidate: Candidate;
  isSelected: boolean;
  onSelect: (id: string) => void;
  disabled?: boolean;
}

/**
 * BallotCard renders a single candidate as a selectable card.
 * Features dark glassmorphism styling with party badge, hover effects,
 * and a selected state with emerald accent.
 */
export default function BallotCard({
  candidate,
  isSelected,
  onSelect,
  disabled = false,
}: BallotCardProps) {
  // Map party names to accent colors for visual differentiation.
  const partyColors: Record<string, string> = {
    "Unity Party": "from-blue-500/20 to-blue-600/10 border-blue-500/30 text-blue-400",
    "Reform Alliance": "from-purple-500/20 to-purple-600/10 border-purple-500/30 text-purple-400",
  };

  const partyColor =
    partyColors[candidate.party] ||
    "from-zinc-500/20 to-zinc-600/10 border-zinc-500/30 text-zinc-400";

  return (
    <button
      onClick={() => onSelect(candidate.id)}
      disabled={disabled}
      className={`group relative w-full rounded-xl border p-5 text-left transition-all duration-300 ${
        isSelected
          ? "border-emerald-500/50 bg-emerald-500/5 shadow-lg shadow-emerald-500/10 ring-1 ring-emerald-500/20"
          : "border-zinc-800 bg-zinc-900/50 hover:border-zinc-700 hover:bg-zinc-900/80"
      } ${disabled ? "cursor-not-allowed opacity-50" : "cursor-pointer"}`}
    >
      {/* Selected Checkmark */}
      {isSelected && (
        <div className="absolute -top-2 -right-2 flex h-6 w-6 items-center justify-center rounded-full bg-emerald-500 shadow-lg animate-in zoom-in">
          <CheckCircle className="h-4 w-4 text-white" />
        </div>
      )}

      {/* Candidate Avatar */}
      <div className="mb-4 flex items-center gap-3">
        <div
          className={`flex h-12 w-12 items-center justify-center rounded-xl bg-gradient-to-br ${partyColor} border`}
        >
          <User className="h-6 w-6" />
        </div>
        <div>
          <h3 className="text-base font-semibold text-zinc-100">
            {candidate.name}
          </h3>
          <span
            className={`inline-flex items-center rounded-md px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider bg-gradient-to-r ${partyColor} border`}
          >
            {candidate.party}
          </span>
        </div>
      </div>

      {/* Description */}
      <p className="text-sm leading-relaxed text-zinc-400">
        {candidate.description}
      </p>

      {/* Vote Count (visible but subtle) */}
      <div className="mt-4 flex items-center justify-between border-t border-zinc-800/50 pt-3">
        <span className="text-xs text-zinc-600">Current Votes</span>
        <span className="font-mono text-sm font-bold text-zinc-400">
          {candidate.vote_count.toLocaleString()}
        </span>
      </div>
    </button>
  );
}
