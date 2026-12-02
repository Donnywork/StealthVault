package signer

import (
	"bytes"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

var swapRouter = common.HexToAddress("0xee567fe1712faf6149d80da1e6934e354124cfe3")
var ethForTokens = crypto.Keccak256([]byte("swapExactETHForTokens(uint256,address[],address,uint256)"))[:4]
var tokensForETH = crypto.Keccak256([]byte("swapExactTokensForETH(uint256,uint256,address[],address,uint256)"))[:4]
var approveSelector = []byte{0x09, 0x5e, 0xa7, 0xb3}

type swapReview struct {
	Action, Input, Minimum string
	Deadline               int64
}

func (r *Review) decodeSwap(tx *types.Transaction) bool {
	data := tx.Data()
	if tx.To() == nil || len(data) < 4 {
		return false
	}
	selector, args := data[:4], data[4:]
	word := func(index int) []byte { return args[index*32 : (index+1)*32] }
	number := func(index int) *big.Int { return new(big.Int).SetBytes(word(index)) }
	address := func(index int, value common.Address) bool {
		return bytes.Equal(word(index), common.LeftPadBytes(value.Bytes(), 32))
	}
	if *tx.To() == sepoliaUSDC && bytes.Equal(selector, approveSelector) {
		r.Operation = "routerApproval"
		if len(args) != 64 || tx.Value().Sign() != 0 || !address(0, swapRouter) || number(1).Sign() == 0 || number(1).Cmp(new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))) == 0 {
			r.refuse("expected an exact USDC allowance for the Sepolia Uniswap V2 router")
			return true
		}
		r.Swap = &swapReview{Action: "Approve Uniswap V2 to spend USDC", Input: FormatUnits(number(1), 6) + " USDC"}
		return true
	}
	if *tx.To() != swapRouter {
		return false
	}
	r.Operation = "routerSwap"
	eth := bytes.Equal(selector, ethForTokens)
	// Exactly two tokens, canonical offset, self as beneficiary, and no trailing bytes.
	// Router02 itself requires the ETH side of the path to be its immutable WETH address.
	offset := 1
	if !eth {
		offset = 2
	}
	if (!eth && !bytes.Equal(selector, tokensForETH)) || len(args) != (offset+6)*32 ||
		number(offset).Cmp(big.NewInt(int64((offset+3)*32))) != 0 || !address(offset+1, r.From) ||
		number(offset+3).Cmp(big.NewInt(2)) != 0 || !number(offset+2).IsInt64() || number(offset+2).Sign() <= 0 ||
		number(offset-1).Sign() == 0 {
		r.refuse("expected a canonical two-token Sepolia swap to the sending address with a positive minimum output")
		return true
	}
	token, wrapped := offset+5, offset+4
	if !eth {
		token, wrapped = wrapped, token
	}
	if !address(token, sepoliaUSDC) || !bytes.Equal(word(wrapped)[:12], make([]byte, 12)) || number(wrapped).Sign() == 0 ||
		address(wrapped, sepoliaUSDC) || (eth && tx.Value().Sign() == 0) || (!eth && (tx.Value().Sign() != 0 || number(0).Sign() == 0)) {
		r.refuse("swap must exchange ETH and Sepolia USDC")
		return true
	}
	s := &swapReview{Action: "Swap on Uniswap V2", Deadline: number(offset + 2).Int64()}
	if eth {
		s.Input = FormatUnits(tx.Value(), 18) + " ETH"
		s.Minimum = FormatUnits(number(0), 6) + " USDC"
	} else {
		s.Input = FormatUnits(number(0), 6) + " USDC"
		s.Minimum = FormatUnits(number(1), 18) + " ETH"
	}
	r.Swap = s
	return true
}
func (s swapReview) summary() string { return fmt.Sprintf("%s · %s", s.Action, s.Input) }
func (s swapReview) expiry() string  { return time.Unix(s.Deadline, 0).UTC().Format(time.RFC3339) }
