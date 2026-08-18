// Package merkle implements a SHA-256 Merkle Tree data structure with
// proof generation and verification. This is used to create a cryptographic
// audit trail where any voter can verify their ballot's inclusion in the
// published election root without revealing other voters' data.
//
// The tree is built bottom-up: leaf hashes are paired and hashed together
// to form parent nodes, continuing until a single root hash remains.
// If the number of leaves at any level is odd, the last leaf is duplicated
// to maintain a complete binary tree structure.
package merkle

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
)

// ErrEmptyTree is returned when attempting to build a tree with no leaves.
var ErrEmptyTree = errors.New("cannot build Merkle tree with zero leaves")

// ErrInvalidLeafIndex is returned when the requested leaf index is out of bounds.
var ErrInvalidLeafIndex = errors.New("leaf index out of bounds")

// MerkleTree holds the complete tree structure including all intermediate layers
// and the root hash. Layers[0] contains the leaf hashes, and the last element
// of the last layer is the root.
type MerkleTree struct {
	// Root is the SHA-256 root hash of the entire tree.
	Root []byte

	// Leaves contains the original leaf hashes (layer 0).
	Leaves [][]byte

	// Layers stores every level of the tree from leaves (index 0) to root.
	// Each layer[i] contains the hashes at depth i.
	Layers [][][]byte
}

// MerkleProof contains the sibling hashes and direction indicators needed
// to reconstruct the path from a leaf to the root. This enables independent
// verification that a specific leaf exists in the tree without needing
// the entire tree.
type MerkleProof struct {
	// Siblings are the sibling hashes along the path from leaf to root.
	Siblings [][]byte

	// Directions indicate whether each sibling is on the left (0) or right (1).
	// Direction[i] == 0 means Siblings[i] is the LEFT sibling (prepended).
	// Direction[i] == 1 means Siblings[i] is the RIGHT sibling (appended).
	Directions []int
}

// NewTree builds a complete SHA-256 Merkle Tree from the provided leaf data.
// Each leaf is hashed with SHA-256 before being inserted into the tree.
// If the number of leaves at any level is odd, the last leaf is duplicated
// to maintain a balanced binary tree.
//
// Returns ErrEmptyTree if leaves is empty.
func NewTree(leaves [][]byte) (*MerkleTree, error) {
	if len(leaves) == 0 {
		return nil, ErrEmptyTree
	}

	// Hash each raw leaf value to produce the leaf layer.
	hashedLeaves := make([][]byte, len(leaves))
	for i, leaf := range leaves {
		h := sha256.Sum256(leaf)
		hashedLeaves[i] = h[:]
	}

	tree := &MerkleTree{
		Leaves: hashedLeaves,
		Layers: [][][]byte{hashedLeaves},
	}

	// Build the tree bottom-up until only the root remains.
	currentLayer := hashedLeaves
	for len(currentLayer) > 1 {
		nextLayer := buildNextLayer(currentLayer)
		tree.Layers = append(tree.Layers, nextLayer)
		currentLayer = nextLayer
	}

	// The root is the single element in the topmost layer.
	tree.Root = currentLayer[0]

	return tree, nil
}

// NewTreeFromHashes builds a Merkle Tree from pre-computed leaf hashes.
// Unlike NewTree, this does NOT hash the leaves again — they are assumed
// to already be SHA-256 digests. This is used when reconstructing a tree
// from stored ballot hashes.
func NewTreeFromHashes(leafHashes [][]byte) (*MerkleTree, error) {
	if len(leafHashes) == 0 {
		return nil, ErrEmptyTree
	}

	// Deep copy to avoid mutation of the input slice.
	hashedLeaves := make([][]byte, len(leafHashes))
	for i, h := range leafHashes {
		cp := make([]byte, len(h))
		copy(cp, h)
		hashedLeaves[i] = cp
	}

	tree := &MerkleTree{
		Leaves: hashedLeaves,
		Layers: [][][]byte{hashedLeaves},
	}

	currentLayer := hashedLeaves
	for len(currentLayer) > 1 {
		nextLayer := buildNextLayer(currentLayer)
		tree.Layers = append(tree.Layers, nextLayer)
		currentLayer = nextLayer
	}

	tree.Root = currentLayer[0]

	return tree, nil
}

// buildNextLayer computes the parent layer from the current layer by
// hashing consecutive pairs. If the layer has an odd number of elements,
// the last element is duplicated before pairing.
func buildNextLayer(layer [][]byte) [][]byte {
	// If odd, duplicate the last element to make it even.
	if len(layer)%2 != 0 {
		layer = append(layer, layer[len(layer)-1])
	}

	nextLayer := make([][]byte, len(layer)/2)
	for i := 0; i < len(layer); i += 2 {
		nextLayer[i/2] = hashPair(layer[i], layer[i+1])
	}

	return nextLayer
}

// hashPair deterministically combines two hashes by concatenating them in
// sorted order (smaller first) and computing SHA-256 of the result.
// This ensures that hash(A, B) == hash(B, A), making the tree order-independent
// at each node level, which simplifies proof verification.
func hashPair(left, right []byte) []byte {
	// Deterministic ordering: always put the lexicographically smaller hash first.
	if bytes.Compare(left, right) > 0 {
		left, right = right, left
	}

	combined := make([]byte, 0, len(left)+len(right))
	combined = append(combined, left...)
	combined = append(combined, right...)

	h := sha256.Sum256(combined)
	return h[:]
}

// GetProof generates a Merkle inclusion proof for the leaf at the specified index.
// The proof contains the sibling hashes along the path from the leaf to the root,
// along with direction indicators showing whether each sibling is left or right.
//
// Returns ErrInvalidLeafIndex if leafIndex is out of bounds.
func (t *MerkleTree) GetProof(leafIndex int) (*MerkleProof, error) {
	if leafIndex < 0 || leafIndex >= len(t.Leaves) {
		return nil, fmt.Errorf("%w: index %d, tree has %d leaves",
			ErrInvalidLeafIndex, leafIndex, len(t.Leaves))
	}

	proof := &MerkleProof{
		Siblings:   make([][]byte, 0),
		Directions: make([]int, 0),
	}

	idx := leafIndex
	for level := 0; level < len(t.Layers)-1; level++ {
		layer := t.Layers[level]

		// Determine the sibling index and direction.
		var siblingIdx int
		var direction int

		if idx%2 == 0 {
			// Current node is left child; sibling is on the right.
			siblingIdx = idx + 1
			direction = 1 // sibling goes to the right
		} else {
			// Current node is right child; sibling is on the left.
			siblingIdx = idx - 1
			direction = 0 // sibling goes to the left
		}

		// Handle the edge case where the layer was padded (odd count).
		// If siblingIdx is out of bounds, the sibling is the duplicate of the current node.
		if siblingIdx >= len(layer) {
			siblingIdx = idx
		}

		sibling := make([]byte, len(layer[siblingIdx]))
		copy(sibling, layer[siblingIdx])

		proof.Siblings = append(proof.Siblings, sibling)
		proof.Directions = append(proof.Directions, direction)

		// Move to the parent index in the next layer.
		idx = idx / 2
	}

	return proof, nil
}

// VerifyProof independently verifies that a leaf hash is included in a
// Merkle tree with the given root by reconstructing the path using the
// provided proof. Returns true if the reconstructed root matches the
// expected root.
//
// This function is stateless — it does not require access to the tree
// structure, making it suitable for client-side verification.
func VerifyProof(leafHash []byte, proof *MerkleProof, expectedRoot []byte) bool {
	if len(proof.Siblings) != len(proof.Directions) {
		return false
	}

	current := make([]byte, len(leafHash))
	copy(current, leafHash)

	for i, sibling := range proof.Siblings {
		if proof.Directions[i] == 0 {
			// Sibling is on the left side.
			current = hashPair(sibling, current)
		} else {
			// Sibling is on the right side.
			current = hashPair(current, sibling)
		}
	}

	return bytes.Equal(current, expectedRoot)
}
