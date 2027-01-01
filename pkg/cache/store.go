package cache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/cache/locations"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/config"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/logger"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/sigintTrap"
	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/walk"
)

var ErrReadOnly = errors.New("cache is read-only")
var ErrCanceled = errors.New("write canceled")

// Store holds all information necessary to access the cache, no matter
// which concrete location (FS, IPFS, memory, etc.) is being used
type Store struct {
	resolvedPaths map[Locator]string
	location      Storer
	chain         string
	rootDir       string
	enabled       bool
	enabledMap    map[walk.CacheType]bool
	latest        base.Timestamp
	skipReads     bool
}

// StoreOptions used by Store
type StoreOptions struct {
	Chain      string
	Location   StoreLocation
	RootDir    string
	Enabled    bool
	EnabledMap map[walk.CacheType]bool
	Latest     base.Timestamp
}

func NewStore(options *StoreOptions) (*Store, error) {
	if options == nil {
		logger.ShouldNotHappen("in NewStore")
	}
	location, err := options.location()
	if err != nil {
		return nil, err
	}
	enabledMap := make(map[walk.CacheType]bool)
	if options.EnabledMap != nil {
		enabledMap = options.EnabledMap
	}
	return &Store{
		location:      location,
		chain:         options.Chain,
		rootDir:       options.rootDir(),
		enabled:       options.Enabled || options.Location == MemoryCache,
		enabledMap:    enabledMap,
		resolvedPaths: make(map[Locator]string),
	}, nil
}

// SkipReads makes every read a miss, even of an item that is there. Writing is not affected: it
// still follows --cache and the enabled kinds. Only testRunner's cache_read_off switch sets it
// (globals.GlobalOptions.TestCache).
func (s *Store) SkipReads() {
	if s != nil {
		s.skipReads = true
	}
}

func (s *Store) SetLatest(ts base.Timestamp) {
	s.latest = ts
}

func (s *Store) IsFinal(ts base.Timestamp) bool {
	return base.IsFinal(s.latest, ts)
}

func (s *Store) resolvePath(value Locator) (string, error) {
	if cachedPath, ok := s.resolvedPaths[value]; ok {
		return cachedPath, nil
	}
	directory, id, extension := value.CacheLocations()
	if directory == "" || id == "" || extension == "" {
		return "", errors.New("empty CacheLocations")
	}
	if filepath.IsAbs(directory) {
		return filepath.Join(directory, (id + "." + extension)), nil
	} else {
		return filepath.Join(s.rootDir, directory, (id + "." + extension)), nil
	}
}

// Write saves value to a location defined by options.Location. If options is nil,
// then FileSystem is used. The value has to implement Locator interface, which
// provides information about in-cache path and ID.
func (s *Store) Write(value Locator) error {
	if !s.enabled {
		return ErrReadOnly
	}
	if itemPath, err := s.resolvePath(value); err != nil {
		return err
	} else {
		ctx, cancel := context.WithCancel(context.Background())
		cleanOnQuit := func() {
			logger.Warn(sigintTrap.TrapMessage)
		}
		trapChannel := sigintTrap.Enable(ctx, cancel, cleanOnQuit)
		defer sigintTrap.Disable(trapChannel)

		if writer, err := s.location.Writer(itemPath); err != nil {
			return err
		} else {
			defer writer.Close()
			buffer := new(bytes.Buffer)
			item := NewItem(buffer)
			if err = item.Encode(value); err != nil {
				return err
			}
			_, err = buffer.WriteTo(writer)
			return err
		}
	}
}

// ReadFromStore retrieves value from a location defined by options.Location. If options is nil,
// then FileSystem is used. The value has to implement Locator interface, which
// provides information about in-cache path
func (s *Store) ReadFromStore(value Locator) error {
	if s.skipReads {
		return locations.ErrNotFound
	}
	if itemPath, err := s.resolvePath(value); err != nil {
		return err
	} else {
		if reader, err := s.location.Reader(itemPath); err != nil {
			return err
		} else {
			// The reader is closed by hand, not deferred: the memory store stays locked while a
			// reader is open, and a stale copy is removed below.
			buffer := new(bytes.Buffer)
			item := NewItem(buffer)
			_, err = io.CopyN(buffer, reader, HeaderByteSize)
			if err != nil && err != io.EOF {
				reader.Close()
				return err
			}
			if err == nil {
				var h *header
				if h, err = item.readHeader(); err == nil && isStale(s.chain, h.FileVersion, value) {
					// A copy written before its type's stale rule, for a block the rule covers,
					// is missing fields. Remove it without reading the rest and report a miss.
					reader.Close()
					_ = s.location.Remove(itemPath)
					return fmt.Errorf("%s: stale copy: %w", itemPath, locations.ErrNotFound)
				}
			}
			if err == nil {
				if _, err = buffer.ReadFrom(reader); err != nil {
					reader.Close()
					return err
				}
				err = item.unmarshal(value)
			}
			reader.Close()
			if err != nil {
				_ = os.Remove(itemPath)
			}
			return err
		}
	}
}

func (s *Store) Stat(value Locator) (*locations.ItemInfo, error) {
	if itemPath, err := s.resolvePath(value); err != nil {
		return nil, err
	} else {
		return s.location.Stat(itemPath)
	}
}

func (s *Store) Remove(value Locator) error {
	if itemPath, err := s.resolvePath(value); err != nil {
		return err
	} else {
		return s.location.Remove(itemPath)
	}
}

func (s *Store) Decache(locators []Locator, procFunc, skipFunc func(*locations.ItemInfo) bool) error {
	for _, locator := range locators {
		if stats, err := s.Stat(locator); err != nil {
			// many locations will not have been cached, but we want to report
			skipFunc(stats)
			continue
		} else {
			// If processor returns false, we don't want to remove this item from the cache
			if !procFunc(stats) {
				continue
			}
			if err := s.Remove(locator); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Store) Enabled() bool {
	return s != nil && s.enabled
}

// SetEnabledKinds sets which kinds of items may be written. A command decides this last, once
// every option is final, so the store is built before it knows (see rpc.Connection.EnableCaches).
func (s *Store) SetEnabledKinds(kinds map[walk.CacheType]bool) {
	if s == nil {
		return
	}
	if kinds == nil {
		kinds = make(map[walk.CacheType]bool)
	}
	s.enabledMap = kinds
}

// WillWrite says whether WriteToStore would write an item of this kind for a block with this
// timestamp: the store is there and on, the kind is enabled, and the block is
// final. A caller that does extra work only to cache it asks this first (statements, #4194).
func (s *Store) WillWrite(cacheType walk.CacheType, ts base.Timestamp) bool {
	return s != nil && s.Enabled() && s.enabledMap[cacheType] && s.IsFinal(ts)
}

// WriteToStore handles caching of any data type that implements the Locator interface. Precondition: Caller
// must ensure caching is enabled and provide all conditions (e.g., isFinal, isWritable).
func (s *Store) WriteToStore(data Locator, cacheType walk.CacheType, ts base.Timestamp, conditions ...bool) error {
	if !s.WillWrite(cacheType, ts) {
		return nil
	}
	for _, cond := range conditions {
		if !cond {
			return nil
		}
	}
	if err := s.Write(data); err != nil {
		return fmt.Errorf("failed to write %s to cache: %w", cacheType.String(), err)
	}
	return nil
}

func (s *StoreOptions) location() (loc Storer, err error) {
	if s == nil {
		logger.ShouldNotHappen("in StoreOptions::location")
		return
	}
	switch s.Location {
	case MemoryCache:
		loc, err = locations.Memory()
	case FsCache:
		fallthrough
	default:
		loc, err = locations.FileSystem()
	}

	return
}

func (s *StoreOptions) rootDir() string {
	if s == nil {
		logger.ShouldNotHappen("in StoreOptions::rootDir")
		return ""
	} else if s.Location == MemoryCache {
		return "memory"
	}

	dir := config.PathToCache(s.Chain)
	if dir != "" {
		return filepath.Join(dir, "v1")
	}
	return s.RootDir
}
