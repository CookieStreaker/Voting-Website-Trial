package merkle

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

// TestNewTree_SingleLeaf verifies the degenerate case where the tree has
// exactly one leaf. The root should be the SHA-256 hash of that single leaf.
func TestNewTree_SingleLeaf(t *testing.T) {
	leaf := []byte("single-ballot-hash")
	tree, err := NewTree([][]byte{leaf})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Root should equal SHA-256(leaf) for a single-leaf tree.
	expected := sha256.Sum256(leaf)
	if !bytes.Equal(tree.Root, expected[:]) {
		t.Errorf("root mismatch\n  got:  %s\n  want: %s",
			hex.EncodeToString(tree.Root), hex.EncodeToString(expected[:]))
	}

	if len(tree.Leaves) != 1 {
		t.Errorf("expected 1 leaf, got %d", len(tree.Leaves))
	}
}

// TestNewTree_EvenLeaves verifies a standard 4-leaf tree produces the correct
// number of layers and a valid root.
func TestNewTree_EvenLeaves(t *testing.T) {
	leaves := [][]byte{
		[]byte("vote-001"),
		[]byte("vote-002"),
		[]byte("vote-003"),
		[]byte("vote-004"),
	}

	tree, err := NewTree(leaves)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 4 leaves → 3 layers: [4 leaves, 2 nodes, 1 root]
	if len(tree.Layers) != 3 {
		t.Errorf("expected 3 layers, got %d", len(tree.Layers))
	}

	if len(tree.Root) != sha256.Size {
		t.Errorf("root should be %d bytes, got %d", sha256.Size, len(tree.Root))
	}

	// Verify the leaf count.
	if len(tree.Leaves) != 4 {
		t.Errorf("expected 4 leaves, got %d", len(tree.Leaves))
	}
}

// TestNewTree_OddLeaves verifies that an odd number of leaves is handled
// by duplicating the last leaf at each odd level.
func TestNewTree_OddLeaves(t *testing.T) {
	leaves := [][]byte{
		[]byte("vote-A"),
		[]byte("vote-B"),
		[]byte("vote-C"),
	}

	tree, err := NewTree(leaves)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 3 leaves → padded to 4 at leaf level → 3 layers
	if len(tree.Root) != sha256.Size {
		t.Errorf("root should be %d bytes, got %d", sha256.Size, len(tree.Root))
	}

	// Verify all original leaves are still accessible.
	if len(tree.Leaves) != 3 {
		t.Errorf("expected 3 leaves, got %d", len(tree.Leaves))
	}
}

// TestNewTree_Empty verifies that building a tree with no leaves returns an error.
func TestNewTree_Empty(t *testing.T) {
	_, err := NewTree([][]byte{})
	if err == nil {
		t.Fatal("expected error for empty leaves, got nil")
	}
	if err != ErrEmptyTree {
		t.Errorf("expected ErrEmptyTree, got: %v", err)
	}
}

// TestGetProof_AllLeaves generates and verifies proofs for every leaf in
// an 8-leaf tree, ensuring complete proof coverage.
func TestGetProof_AllLeaves(t *testing.T) {
	leaves := make([][]byte, 8)
	for i := range leaves {
		leaves[i] = []byte(fmt.Sprintf("ballot-%03d", i))
	}

	tree, err := NewTree(leaves)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for i := 0; i < len(leaves); i++ {
		proof, proofErr := tree.GetProof(i)
		if proofErr != nil {
			t.Errorf("leaf %d: unexpected proof error: %v", i, proofErr)
			continue
		}

		// Each proof in a tree of depth 3 (8 leaves → log2(8)=3) should have 3 siblings.
		if len(proof.Siblings) != 3 {
			t.Errorf("leaf %d: expected 3 siblings, got %d", i, len(proof.Siblings))
		}

		// Verify the proof against the root.
		leafHash := sha256.Sum256(leaves[i])
		if !VerifyProof(leafHash[:], proof, tree.Root) {
			t.Errorf("leaf %d: proof verification failed", i)
		}
	}
}

// TestGetProof_InvalidIndex verifies that out-of-bounds indices return an error.
func TestGetProof_InvalidIndex(t *testing.T) {
	tree, _ := NewTree([][]byte{[]byte("a"), []byte("b")})

	_, err := tree.GetProof(-1)
	if err == nil {
		t.Error("expected error for negative index")
	}

	_, err = tree.GetProof(2)
	if err == nil {
		t.Error("expected error for index >= leaf count")
	}
}

// TestVerifyProof_Valid verifies that a correctly generated proof validates
// against the tree root.
func TestVerifyProof_Valid(t *testing.T) {
	leaves := [][]byte{
		[]byte("alpha"),
		[]byte("bravo"),
		[]byte("charlie"),
		[]byte("delta"),
	}

	tree, _ := NewTree(leaves)

	// Verify proof for leaf index 2 ("charlie").
	proof, _ := tree.GetProof(2)
	leafHash := sha256.Sum256(leaves[2])

	if !VerifyProof(leafHash[:], proof, tree.Root) {
		t.Error("valid proof should verify as true")
	}
}

// TestVerifyProof_Tampered verifies that a modified leaf hash causes
// proof verification to fail.
func TestVerifyProof_Tampered(t *testing.T) {
	leaves := [][]byte{
		[]byte("alpha"),
		[]byte("bravo"),
		[]byte("charlie"),
		[]byte("delta"),
	}

	tree, _ := NewTree(leaves)
	proof, _ := tree.GetProof(1)

	// Tamper with the leaf: hash a different value.
	tamperedHash := sha256.Sum256([]byte("TAMPERED"))

	if VerifyProof(tamperedHash[:], proof, tree.Root) {
		t.Error("tampered leaf should NOT verify as true")
	}
}

// TestVerifyProof_WrongRoot verifies that a proof fails against
// an incorrect root hash.
func TestVerifyProof_WrongRoot(t *testing.T) {
	leaves := [][]byte{
		[]byte("alpha"),
		[]byte("bravo"),
		[]byte("charlie"),
		[]byte("delta"),
	}

	tree, _ := NewTree(leaves)
	proof, _ := tree.GetProof(0)
	leafHash := sha256.Sum256(leaves[0])

	// Use a completely wrong root.
	wrongRoot := sha256.Sum256([]byte("wrong-root"))

	if VerifyProof(leafHash[:], proof, wrongRoot[:]) {
		t.Error("proof should NOT verify against a wrong root")
	}
}

// TestNewTreeFromHashes verifies that building a tree from pre-computed hashes
// produces a valid tree with working proofs.
func TestNewTreeFromHashes(t *testing.T) {
	// Pre-compute hashes like the repository would store them.
	rawLeaves := [][]byte{
		[]byte("ballot-hash-1"),
		[]byte("ballot-hash-2"),
		[]byte("ballot-hash-3"),
		[]byte("ballot-hash-4"),
	}

	precomputed := make([][]byte, len(rawLeaves))
	for i, leaf := range rawLeaves {
		h := sha256.Sum256(leaf)
		precomputed[i] = h[:]
	}

	tree, err := NewTreeFromHashes(precomputed)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Generate and verify a proof for leaf index 2.
	proof, _ := tree.GetProof(2)
	if !VerifyProof(precomputed[2], proof, tree.Root) {
		t.Error("proof from pre-computed hash tree should verify")
	}
}

// TestVerifyProof_MismatchedLengths verifies that mismatched sibling/direction
// counts cause verification to fail gracefully.
func TestVerifyProof_MismatchedLengths(t *testing.T) {
	fakeHash := sha256.Sum256([]byte("fake"))
	fakeRoot := sha256.Sum256([]byte("root"))

	proof := &MerkleProof{
		Siblings:   [][]byte{fakeHash[:], fakeHash[:]},
		Directions: []int{0}, // Mismatched: 2 siblings but only 1 direction
	}

	if VerifyProof(fakeHash[:], proof, fakeRoot[:]) {
		t.Error("mismatched siblings/directions should fail verification")
	}
}

// BenchmarkNewTree_10000 benchmarks tree construction with 10,000 leaves,
// simulating a medium-scale election.
func BenchmarkNewTree_10000(b *testing.B) {
	leaves := make([][]byte, 10000)
	for i := range leaves {
		leaves[i] = []byte(fmt.Sprintf("benchmark-ballot-%05d", i))
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := NewTree(leaves)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGetProof benchmarks proof generation for a tree with 10,000 leaves.
func BenchmarkGetProof(b *testing.B) {
	leaves := make([][]byte, 10000)
	for i := range leaves {
		leaves[i] = []byte(fmt.Sprintf("benchmark-ballot-%05d", i))
	}

	tree, _ := NewTree(leaves)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := tree.GetProof(i % len(leaves))
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkVerifyProof benchmarks proof verification for a tree with 10,000 leaves.
func BenchmarkVerifyProof(b *testing.B) {
	leaves := make([][]byte, 10000)
	for i := range leaves {
		leaves[i] = []byte(fmt.Sprintf("benchmark-ballot-%05d", i))
	}

	tree, _ := NewTree(leaves)
	proof, _ := tree.GetProof(5000)
	leafHash := sha256.Sum256(leaves[5000])

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		VerifyProof(leafHash[:], proof, tree.Root)
	}
}
