package iplocate

import (
	"context"
	"fmt"

	ipservice "github.com/lionsoul2014/ip2region/binding/golang/service"
)

// PolicySource identifies one immutable input during gateway compilation.
// Production callers serialize source replacement with gateway publication.
type PolicySource struct {
	Path, Format string
	V6 bool
}

func (p PolicySource) SupportsDistrict() bool { return districtFormat(p.Format) }

type PolicyPublisher func(context.Context, PolicySource, func() error) error

// SetPolicyPublisher is startup-only, before any database workers begin.
func (s *Service) SetPolicyPublisher(p PolicyPublisher) { s.policyPublisher = p }

func (s *Service) PolicySources() [2]PolicySource {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return [2]PolicySource{
		{Path:s.v4Path,Format:s.v4Format},
		{Path:s.v6Path,Format:s.v6Format,V6:true},
	}
}

// publishDatabase transfers ownership of next. Prepare a complete gateway
// candidate before persisting the selection; a failed preparation closes next
// without changing the database, the old policy or its active listeners.
func (s *Service) publishDatabase(ctx context.Context,next *ipservice.Ip2Region,source PolicySource,finalPath string,persist func()error) error {
	installed := false
	defer func(){if !installed {next.Close()}}()
	commit := func()error {
		if err:=ctx.Err();err!=nil{return err}
		if installed{return fmt.Errorf("database already published")}
		if persist!=nil {if err:=persist();err!=nil{return err}}
		s.installDatabaseFormat(next,finalPath,source.V6,source.Format)
		installed=true
		return nil
	}
	if s.policyPublisher!=nil {
		if err:=s.policyPublisher(ctx,source,commit);err!=nil{return err}
		if !installed{return fmt.Errorf("database publication did not commit")}
		return nil
	}
	return commit()
}
