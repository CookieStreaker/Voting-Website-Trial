"use client";

import { useState, useEffect } from "react";
import { Vote, Loader2, Copy, CheckCircle, Shield, Hash } from "lucide-react";
import BallotCard from "@/components/BallotCard";
import {
  getElections,
  getCandidates,
  castVote,
  type Election,
  type Candidate,
  type CastVoteResponse,
  ApiError,
} from "@/lib/api";

/**
 * Voting Terminal — the primary voter-facing page.
 * Allows selecting an election, entering a voter token,
 * choosing a candidate, and casting a ballot.
 * On success, displays a cryptographic receipt dialog.
 */
export default function VotingPage() {
  const [elections, setElections] = useState<Election[]>([]);
  const [selectedElection, setSelectedElection] = useState<string>("");
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  const [selectedCandidate, setSelectedCandidate] = useState<string>("");
  const [voterToken, setVoterToken] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [receipt, setReceipt] = useState<CastVoteResponse | null>(null);
  const [copied, setCopied] = useState(false);

  // Load elections on mount.
  useEffect(() => {
    getElections()
      .then((data) => {
        setElections(data);
        if (data.length > 0) {
          setSelectedElection(data[0].id);
        }
      })
      .catch((err) => setError(`Failed to load elections: ${err.message}`));
  }, []);

  // Load candidates when election changes.
  useEffect(() => {
    if (!selectedElection) return;
    getCandidates(selectedElection)
      .then(setCandidates)
      .catch((err) => setError(`Failed to load candidates: ${err.message}`));
  }, [selectedElection]);

  const handleCastVote = async () => {
    if (!selectedElection || !selectedCandidate || !voterToken.trim()) {
      setError("Please select an election, a candidate, and enter your voter token.");
      return;
    }

    setLoading(true);
    setError(null);

    try {
      const result = await castVote({
        election_id: selectedElection,
        voter_token: voterToken.trim(),
        candidate_id: selectedCandidate,
      });
      setReceipt(result);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          setError("⚠️ You have already voted in this election. Each voter token can only be used once.");
        } else if (err.status === 401) {
          setError("❌ Invalid voter token. Please check your token and try again.");
        } else if (err.status === 403) {
          setError("🔒 This election is closed and no longer accepting votes.");
        } else {
          setError(err.message);
        }
      } else {
        setError("An unexpected error occurred. Please try again.");
      }
    } finally {
      setLoading(false);
    }
  };

  const copyToClipboard = async (text: string) => {
    await navigator.clipboard.writeText(text);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  // Receipt Dialog
  if (receipt) {
    return (
      <div className="flex min-h-[70vh] items-center justify-center">
        <div className="w-full max-w-lg animate-in space-y-6 rounded-2xl border border-emerald-500/20 bg-zinc-900/80 p-8 shadow-2xl shadow-emerald-500/5">
          {/* Success Header */}
          <div className="text-center space-y-2">
            <div className="mx-auto flex h-16 w-16 items-center justify-center rounded-2xl bg-emerald-500/10 border border-emerald-500/20">
              <CheckCircle className="h-8 w-8 text-emerald-400" />
            </div>
            <h1 className="text-2xl font-bold text-zinc-100">Ballot Cast Successfully</h1>
            <p className="text-sm text-zinc-400">
              Your vote has been cryptographically recorded. Save your receipt for verification.
            </p>
          </div>

          {/* Receipt Details */}
          <div className="space-y-3">
            <ReceiptField
              icon={<Shield className="h-3.5 w-3.5" />}
              label="Receipt ID"
              value={receipt.receipt_id}
              onCopy={() => copyToClipboard(receipt.receipt_id)}
              copied={copied}
            />
            <ReceiptField
              icon={<Hash className="h-3.5 w-3.5" />}
              label="Ballot SHA-256 Hash"
              value={receipt.ballot_hash}
              onCopy={() => copyToClipboard(receipt.ballot_hash)}
              copied={false}
            />
            <div className="grid grid-cols-2 gap-3">
              <div className="rounded-lg bg-zinc-950 border border-zinc-800 p-3">
                <div className="text-[10px] font-semibold uppercase tracking-wider text-zinc-600 mb-1">
                  Leaf Index
                </div>
                <div className="font-mono text-sm text-zinc-200">
                  #{receipt.leaf_index}
                </div>
              </div>
              <div className="rounded-lg bg-zinc-950 border border-zinc-800 p-3">
                <div className="text-[10px] font-semibold uppercase tracking-wider text-zinc-600 mb-1">
                  Cast At
                </div>
                <div className="text-sm text-zinc-200">
                  {new Date(receipt.cast_at).toLocaleTimeString()}
                </div>
              </div>
            </div>
          </div>

          {/* Actions */}
          <div className="flex gap-3">
            <button
              onClick={() => window.location.href = `/verify?receipt=${receipt.receipt_id}`}
              className="flex-1 rounded-lg bg-emerald-500/10 border border-emerald-500/20 px-4 py-2.5 text-sm font-semibold text-emerald-400 hover:bg-emerald-500/20 transition-colors"
            >
              Verify Ballot
            </button>
            <button
              onClick={() => {
                setReceipt(null);
                setSelectedCandidate("");
                setVoterToken("");
              }}
              className="flex-1 rounded-lg bg-zinc-800 px-4 py-2.5 text-sm font-semibold text-zinc-300 hover:bg-zinc-700 transition-colors"
            >
              New Vote
            </button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-8">
      {/* Hero Section */}
      <div className="space-y-2">
        <h1 className="text-3xl font-bold text-zinc-100">
          Voting Terminal
        </h1>
        <p className="text-zinc-400">
          Select your election, enter your secure voter token, and cast your ballot.
          Every vote is cryptographically sealed with a SHA-256 hash.
        </p>
      </div>

      {/* Election Selector & Voter Token */}
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {/* Election Dropdown */}
        <div className="space-y-2">
          <label className="text-xs font-semibold uppercase tracking-wider text-zinc-500">
            Election
          </label>
          <select
            value={selectedElection}
            onChange={(e) => {
              setSelectedElection(e.target.value);
              setSelectedCandidate("");
            }}
            className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm text-zinc-200 focus:border-emerald-500/50 focus:ring-1 focus:ring-emerald-500/20 outline-none"
          >
            {elections.map((e) => (
              <option key={e.id} value={e.id}>
                {e.title} ({e.status})
              </option>
            ))}
          </select>
        </div>

        {/* Voter Token Input */}
        <div className="space-y-2">
          <label className="text-xs font-semibold uppercase tracking-wider text-zinc-500">
            Voter Token
          </label>
          <input
            type="text"
            value={voterToken}
            onChange={(e) => setVoterToken(e.target.value)}
            placeholder="Enter your unique voter token..."
            className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-4 py-3 font-mono text-sm text-zinc-200 placeholder:text-zinc-700 focus:border-emerald-500/50 focus:ring-1 focus:ring-emerald-500/20 outline-none"
          />
        </div>
      </div>

      {/* Error Banner */}
      {error && (
        <div className="rounded-lg border border-red-500/20 bg-red-500/5 px-4 py-3 text-sm text-red-400 animate-in">
          {error}
        </div>
      )}

      {/* Candidate Cards */}
      <div className="space-y-3">
        <h2 className="text-lg font-semibold text-zinc-200">Select Your Candidate</h2>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {candidates.map((candidate) => (
            <BallotCard
              key={candidate.id}
              candidate={candidate}
              isSelected={selectedCandidate === candidate.id}
              onSelect={setSelectedCandidate}
              disabled={loading}
            />
          ))}
        </div>
      </div>

      {/* Cast Vote Button */}
      <button
        onClick={handleCastVote}
        disabled={loading || !selectedCandidate || !voterToken.trim()}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-600 px-6 py-4 text-base font-bold text-white shadow-lg shadow-emerald-500/20 transition-all hover:bg-emerald-500 hover:shadow-emerald-500/30 disabled:cursor-not-allowed disabled:opacity-40 disabled:shadow-none"
      >
        {loading ? (
          <>
            <Loader2 className="h-5 w-5 animate-spin" />
            Casting Ballot...
          </>
        ) : (
          <>
            <Vote className="h-5 w-5" />
            Cast Your Vote
          </>
        )}
      </button>
    </div>
  );
}

/** Receipt field component with copy functionality. */
function ReceiptField({
  icon,
  label,
  value,
  onCopy,
  copied,
}: {
  icon: React.ReactNode;
  label: string;
  value: string;
  onCopy: () => void;
  copied: boolean;
}) {
  return (
    <div className="rounded-lg bg-zinc-950 border border-zinc-800 p-3">
      <div className="flex items-center justify-between mb-1">
        <div className="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider text-zinc-600">
          {icon}
          {label}
        </div>
        <button
          onClick={onCopy}
          className="flex items-center gap-1 text-[10px] text-zinc-600 hover:text-emerald-400 transition-colors"
        >
          {copied ? (
            <CheckCircle className="h-3 w-3 text-emerald-400" />
          ) : (
            <Copy className="h-3 w-3" />
          )}
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <code className="break-all font-mono text-xs text-zinc-300">
        {value}
      </code>
    </div>
  );
}
