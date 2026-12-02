package iplocate

// LocalOptions identifies the installed XDB revision used to enrich visitor
// records. No visitor IP leaves the process for attribution.
type LocalOptions struct{LocalRevision string}
func(s *Service) Options()LocalOptions{return LocalOptions{LocalRevision:s.localRevision()}}
func(o LocalOptions) CacheKey(ip string)string{return "local-v3:"+o.LocalRevision+":"+ip}
func(s *Service) ParseRegion(ip string)Region{return s.LocalRegion(ip)}
