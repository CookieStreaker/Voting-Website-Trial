"use client";

import { useState, useEffect, Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { Search, Loader2, AlertTriangle } from "lucide-react";
import MerkleTreeViewer from "@/components/MerkleTreeViewer";
import { verifyBallot, type MerkleProofResponse, ApiError } from "@/lib/api";

/**
 * Inner component that uses useSearchParams.
 * Separated to allow Suspense boundary.
 */
function VerifyContent() {
  const searchParams = useSearchParams();
  const [receiptId, setReceiptId] = useState(searchParams.get("receipt") || "");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [proof, setProof] = useState<MerkleProofResponse | null>(null);

  // Auto-verify if receipt ID is provided via URL query parameter.
  useEffect(() => {
    const receipt = searchParams.get("receipt");
    if (receipt) {
      setReceiptId(receipt);
      handleVerify(receipt);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleVerify = async (id?: string) => {
    const targetId = id || receiptId.trim();
    if (!targetId) {
      setError("Please enter a Receipt ID to verify.");
      return;
    }

    setLoading(true);
    setError(null);
    setProof(null);

    try {
      const result = await verifyBallot(targetId);
      setProof(result);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 404) {
          setError(
            "No ballot found with this Receipt ID. Please check and try again."
          );
        } else {
          setError(err.message);
        }
      } else {
        setError("An unexpected error occurred during verification.");
      }
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="space-y-8">
      {/* Header */}
      <div className="space-y-2">
        <h1 className="text-3xl font-bold text-zinc-100">
          Audit Inspector
        </h1>
        <p className="text-zinc-400">
          Verify your ballot&apos;s cryptographic inclusion in the election&apos;s Merkle tree.
          Paste your Receipt ID below to generate and inspect the proof.
        </p>
      </div>

      {/* Search Form */}
      <div className="flex gap-3">
        <div className="relative flex-1">
          <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-zinc-600" />
          <input
            type="text"
            value={receiptId}
            onChange={(e) => setReceiptId(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && handleVerify()}
            placeholder="Enter your Receipt ID (e.g., 3fa85f64-5717-4562-b3fc-2c963f66afa6)"
            className="w-full rounded-lg border border-zinc-800 bg-zinc-900 py-3 pl-10 pr-4 font-mono text-sm text-zinc-200 placeholder:text-zinc-700 focus:border-emerald-500/50 focus:ring-1 focus:ring-emerald-500/20 outline-none"
          />
        </div>
        <button
          onClick={() => handleVerify()}
          disabled={loading || !receiptId.trim()}
          className="flex items-center gap-2 rounded-lg bg-emerald-600 px-6 py-3 text-sm font-semibold text-white transition-all hover:bg-emerald-500 disabled:cursor-not-allowed disabled:opacity-40"
        >
          {loading ? (
            <>
              <Loader2 className="h-4 w-4 animate-spin" />
              Verifying...
            </>
          ) : (
            <>
              <Search className="h-4 w-4" />
              Verify
            </>
          )}
        </button>
      </div>

      {/* Error */}
      {error && (
        <div className="flex items-start gap-3 rounded-lg border border-red-500/20 bg-red-500/5 px-4 py-3 animate-in">
          <AlertTriangle className="mt-0.5 h-4 w-4 flex-shrink-0 text-red-400" />
          <p className="text-sm text-red-400">{error}</p>
        </div>
      )}

      {/* Merkle Proof Visualization */}
      {proof && <MerkleTreeViewer proof={proof} />}

      {/* How It Works Section */}
      {!proof && !error && (
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/30 p-6 space-y-4">
          <h2 className="text-lg font-semibold text-zinc-200">
            How Verification Works
          </h2>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
            <StepCard
              step={1}
              title="Find Your Ballot"
              description="Your Receipt ID is looked up in the immutable ballot database to find your SHA-256 ballot hash."
            />
            <StepCard
              step={2}
              title="Build Merkle Tree"
              description="All ballot hashes for the election are assembled into a SHA-256 Merkle Tree, producing a single root hash."
            />
            <StepCard
              step={3}
              title="Verify Inclusion"
              description="A cryptographic proof (sibling hashes + directions) is generated proving your ballot hash exists in the tree."
            />
          </div>
        </div>
      )}
    </div>
  );
}

/**
 * Verify Page — Audit Inspector.
 * Allows any user to paste their Receipt ID and visually inspect
 * the Merkle inclusion proof verifying ballot integrity.
 */
export default function VerifyPage() {
  return (
    <Suspense
      fallback={
        <div className="flex items-center justify-center min-h-[40vh]">
          <Loader2 className="h-8 w-8 animate-spin text-zinc-600" />
        </div>
      }
    >
      <VerifyContent />
    </Suspense>
  );
}

/** Step card for the "How It Works" section. */
function StepCard({
  step,
  title,
  description,
}: {
  step: number;
  title: string;
  description: string;
}) {
  return (
    <div className="space-y-2 rounded-lg bg-zinc-900/50 border border-zinc-800/50 p-4">
      <div className="flex items-center gap-2">
        <div className="flex h-6 w-6 items-center justify-center rounded bg-emerald-500/10 border border-emerald-500/20 text-xs font-bold text-emerald-400">
          {step}
        </div>
        <h3 className="text-sm font-semibold text-zinc-200">{title}</h3>
      </div>
      <p className="text-xs leading-relaxed text-zinc-500">{description}</p>
    </div>
  );
}
