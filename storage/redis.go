package storage

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
	logging "github.com/ipfs/go-log/v2"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/types"
)

var log = logging.Logger("storage")

type DB struct {
	*redis.Client
	coin   string
	shares chan *types.Share
}

func NewStorage(coinName string, options *config.RedisOptions) *DB {
	client := redis.NewClient(options.ToRedisOptions())
	if client == nil {
		log.Panic("failed to connect to the redis server. If you dont wanna db storage please delete redis config in config file")
		return nil
	}

	result, err := client.Ping(context.Background()).Result()
	if err != nil || strings.ToLower(result) != "pong" {
		log.Panicf("failed to connect to the redis server: %s %s", result, err)
	}

	db := &DB{
		Client: client,
		coin:   coinName,
		shares: make(chan *types.Share, 4096),
	}
	go db.shareWriter()
	return db
}

func (s *DB) PutShare(share *types.Share) {
	s.shares <- share
}

// shareWriter drains the queue and applies each share in submission order.
func (s *DB) shareWriter() {
	for job := range s.shares {
		s.putShareNow(job)
	}
}

func (s *DB) putShareNow(share *types.Share) {
	now := time.Now().Unix()

	ppl := s.Pipeline()
	ctx := context.Background()

	verdict := shareVerdict(share.ErrorCode)
	s.queueVerdict(ctx, ppl, verdict, now)
	if verdict == "stale" || verdict == "unavailable" {
		ppl.HIncrBy(ctx, s.coin+":pool", verdict+"Shares", 1)
		if _, err := ppl.Exec(ctx); err != nil {
			log.Error(err)
		}
		return
	}
	strDiff := strconv.FormatFloat(share.Diff, 'f', 5, 64)
	ppl.SAdd(ctx, s.coin+":pool:miners", share.Miner)              // miner index
	ppl.SAdd(ctx, s.coin+":miner:"+share.Miner+":rigs", share.Rig) // rig index

	var seq int64
	if share.ErrorCode == 0 {
		log.Debug("recording valid share")
		seq, _ = s.Incr(ctx, s.coin+":shares:seq").Result()
		s.aggregate(ctx, ppl, now, share.Diff)
		ppl.HIncrByFloat(ctx, s.coin+":shares:roundCurrent", share.Miner, share.Diff)
		ppl.HIncrBy(ctx, s.coin+":miners:validShares", share.Miner, 1)

		ppl.HIncrBy(ctx, s.coin+":pool", "validShares", 1)

		// Work-rate series, scored by unix time. The member carries the share's
		// sequence number so equal-difficulty shares stay distinct (a bare
		// difficulty member would collapse them into one). Entries older than
		// the longest reporting window are trimmed on write.
		member := strDiff + ":" + strconv.FormatInt(seq, 10)
		cutoff := strconv.FormatInt(now-rateRetention, 10)
		if share.Mode == "pool" || share.Mode == "solo" {
			for _, key := range []string{s.coin + ":mode:" + share.Mode + ":shares", s.coin + ":mode:" + share.Mode + ":miner:" + share.Miner + ":hashes"} {
				ppl.ZAdd(ctx, key, &redis.Z{Score: float64(now), Member: member})
				ppl.ZRemRangeByScore(ctx, key, "-inf", "("+cutoff)
			}
		}
		for _, key := range []string{
			s.coin + ":pool:shares",
			s.coin + ":miner:" + share.Miner + ":hashes",
			s.coin + ":miner:" + share.Miner + ":rig:" + share.Rig + ":hashes",
		} {
			ppl.ZAdd(ctx, key, &redis.Z{Score: float64(now), Member: member})
			retentionCutoff := cutoff
			if key == s.coin+":pool:shares" {
				retentionCutoff = strconv.FormatInt(now-8*86400, 10)
			}
			ppl.ZRemRangeByScore(ctx, key, "-inf", "("+retentionCutoff)
		}

	} else {
		log.Warn("recording invalid share")
		ppl.HIncrBy(ctx, s.coin+":miners:invalidShares", share.Miner, 1)

		ppl.HIncrBy(ctx, s.coin+":pool", "invalidShares", 1)
	}

	_, err := ppl.Exec(ctx)
	if err != nil {
		log.Error(err)
	}
}

func (s *DB) GetMinerIndex() ([]string, error) {
	return s.SMembers(context.Background(), s.coin+":pool:miners").Result()
}

func (s *DB) GetRigIndex(minerName string) ([]string, error) {
	return s.SMembers(context.Background(), s.coin+":miner:"+minerName+":rigs").Result()
}

// GetCurrentRoundCount will return a total diff of shares the miner submitted
func (s *DB) GetMinerCurrentRoundContrib(minerName string) (float64, error) {
	value, err := s.HGet(context.Background(), s.coin+":shares:roundCurrent", minerName).Float64()
	if err == redis.Nil {
		return 0, nil
	}
	return value, err
}

// GetMinerTotalShares will return the number of all valid shares
func (s *DB) GetPoolTotalValidShares() (uint64, error) {
	return s.HGet(context.Background(), s.coin+":pool", "validShares").Uint64()
}

// GetMinerTotalShares will return the number of all valid blocks
func (s *DB) GetPoolTotalValidBlocks() (uint64, error) {
	return s.HGet(context.Background(), s.coin+":pool", "validBlocks").Uint64()
}

// GetMinerTotalShares will return the number of all invalid shares
func (s *DB) GetPoolTotalInvalidShares() (uint64, error) {
	return s.HGet(context.Background(), s.coin+":pool", "invalidShares").Uint64()
}

// GetMinerTotalShares will return the number of all invalid blocks
func (s *DB) GetPoolTotalInvalidBlocks() (uint64, error) {
	return s.HGet(context.Background(), s.coin+":pool", "invalidBlocks").Uint64()
}

// rateRetention is how long work-rate samples are kept: the longest window
// reported by the API (24h) plus a margin.
const rateRetention = 25 * 60 * 60

// rate sums the share difficulty recorded in key with a timestamp in
// [from, to] and returns it per second.
func (s *DB) rate(key string, from, to int64) (float64, error) {
	if to <= from {
		return 0, nil
	}
	members, err := s.ZRangeByScore(context.Background(), key, &redis.ZRangeBy{
		Min: strconv.FormatInt(from, 10),
		Max: strconv.FormatInt(to, 10),
	}).Result()
	if err != nil {
		return 0, err
	}
	return sumRate(members, to-from)
}

func sumRate(members []string, seconds int64) (float64, error) {
	var total float64
	for _, member := range members {
		// "<diff>:<seq>"; older entries were a bare "<diff>".
		diff, err := strconv.ParseFloat(strings.SplitN(member, ":", 2)[0], 64)
		if err != nil {
			return 0, err
		}
		total += diff
	}
	return total / float64(seconds), nil
}

// GetRigHashrate returns a rig's accepted share difficulty per second over [from, to].
func (s *DB) GetRigHashrate(minerName, rigName string, from, to int64) (float64, error) {
	return s.rate(s.coin+":miner:"+minerName+":rig:"+rigName+":hashes", from, to)
}

// GetMinerHashrate returns a miner's accepted share difficulty per second over [from, to].
func (s *DB) GetMinerHashrate(minerName string, from, to int64) (float64, error) {
	return s.rate(s.coin+":miner:"+minerName+":hashes", from, to)
}

// GetPoolHashrate returns the pool's accepted share difficulty per second over [from, to].
func (s *DB) GetPoolHashrate(from, to int64) (float64, error) {
	return s.rate(s.coin+":pool:shares", from, to)
}

// GetCurrentRoundCount will return a total diff of shares the miner submitted
func (s *DB) GetMinerRigs(minerName string) (float64, error) {
	return s.HGet(context.Background(), s.coin+":shares:contrib", minerName).Float64()
}

func (s *DB) ModeHashrate(mode, miner string, from, to int64) (float64, error) {
	key := s.coin + ":mode:" + mode + ":shares"
	if miner != "" {
		key = s.coin + ":mode:" + mode + ":miner:" + miner + ":hashes"
	}
	return s.rate(key, from, to)
}

// ModeHashrates reads a mode total (empty wallet) and wallet rates in bounded
// Redis pipelines, avoiding a round trip per connected wallet.
func (s *DB) ModeHashrates(ctx context.Context, mode string, wallets []string, from, to int64) (map[string]float64, error) {
	out := make(map[string]float64, len(wallets)+1)
	keys := make([]string, 0, len(wallets)+1)
	keys = append(keys, "")
	keys = append(keys, wallets...)
	if to <= from {
		return out, nil
	}
	rangeBy := &redis.ZRangeBy{Min: strconv.FormatInt(from, 10), Max: strconv.FormatInt(to, 10)}
	for start := 0; start < len(keys); start += 128 {
		end := start + 128
		if end > len(keys) {
			end = len(keys)
		}
		pipeline := s.Pipeline()
		commands := make([]*redis.StringSliceCmd, 0, end-start)
		for _, wallet := range keys[start:end] {
			key := s.coin + ":mode:" + mode + ":shares"
			if wallet != "" {
				key = s.coin + ":mode:" + mode + ":miner:" + wallet + ":hashes"
			}
			commands = append(commands, pipeline.ZRangeByScore(ctx, key, rangeBy))
		}
		if _, err := pipeline.Exec(ctx); err != nil {
			return nil, err
		}
		for i, command := range commands {
			members, err := command.Result()
			if err != nil {
				return nil, err
			}
			value, err := sumRate(members, to-from)
			if err != nil {
				return nil, err
			}
			out[keys[start+i]] = value
		}
	}
	return out, nil
}
