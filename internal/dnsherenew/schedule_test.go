package dnsherenew

import ("testing";"time";"context";"path/filepath";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/settings";"github.com/fonu/fonu/internal/scheduler")
func TestScheduledTimePreservesConfiguredTimezone(t *testing.T){
 loc:=time.FixedZone("UTC+8",8*3600)
 want:=time.Date(2026,12,4,0,0,0,0,time.UTC)
 for _,raw:=range []string{"2026-12-04 08:00:00","2026-12-04T00:00:00Z"}{
  got,ok:=parseScheduledTime(raw,loc)
  if !ok||!got.Equal(want){t.Fatalf("%s: %v",raw,got)}
 }
}

func TestDomainToggleReschedulesAndWorkerHonorsAccountSwitch(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"test.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=settings.NewStore(conn);s:=NewService(store,nil,nil)
 future:=time.Now().Add(7*24*time.Hour).UTC().Format(time.RFC3339)
 if err=s.saveRecords(ctx,[]accountRecord{{ID:"enabled",AutoRenew:true,NextCheckAt:future},{ID:"disabled",AutoRenew:false,NextCheckAt:future}});err!=nil{t.Fatal(err)}
 if err=s.SetDomainAutoRenew(ctx,"example.test",false);err!=nil{t.Fatal(err)}
 if err=s.SetDomainAutoRenew(ctx,"example.test",true);err!=nil{t.Fatal(err)}
 rows,err:=s.loadRecords(ctx);if err!=nil||rows[0].NextCheckAt!=""||rows[1].NextCheckAt!=future{t.Fatalf("schedule: %+v %v",rows,err)}
 result:=make(chan error,1)
 worker:=scheduler.New(scheduler.Job{Name:"dnshe",Interval:time.Hour,RunErr:func(ctx context.Context)error{err:=s.TickErr(ctx);select{case result<-err:default:};return err}})
 worker.Start(ctx)
 select{case err=<-result:if err==nil{t.Fatal("missing credentials reported successful")};case <-time.After(3*time.Second):t.Fatal("scheduler did not run")}
 rows,err=s.loadRecords(ctx);if err!=nil||rows[0].LastRunAt==""||rows[0].LastRunInfo==""||rows[1].LastRunAt!=""{t.Fatalf("worker result: %+v %v",rows,err)}
 cancel();wait,stop:=context.WithTimeout(context.Background(),time.Second);defer stop();if err=worker.Wait(wait);err!=nil{t.Fatal(err)}
}


func TestDeletedLegacyAccountDoesNotReappear(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	if err := db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil { t.Fatal(err) }
	store := settings.NewStore(conn)
	if err := store.SetMany(ctx, map[string]string{
		settings.KeyDNSHEAPIKey: "legacy-key",
		settings.KeyDNSHEAPISecret: "legacy-secret",
		settings.KeyDNSHEAutoRenew: "true",
	}); err != nil { t.Fatal(err) }
	s := NewService(store, nil, nil)
	accounts, err := s.ListAccounts(ctx)
	if err != nil || len(accounts) != 1 { t.Fatalf("legacy migration: %v, %v", accounts, err) }
	if err := s.DeleteAccount(ctx, accounts[0].ID); err != nil { t.Fatal(err) }
	// Simulate restarting the application and running both entry points.
	s = NewService(store, nil, nil)
	if err := s.TickErr(ctx); err != nil { t.Fatal(err) }
	accounts, err = s.ListAccounts(ctx)
	if err != nil || len(accounts) != 0 { t.Fatalf("deleted account reappeared: %v, %v", accounts, err) }
	if err := s.SetDomainAutoRenew(ctx, "example.test", true); err != nil { t.Fatal(err) }
	accounts, err = s.ListAccounts(ctx)
	if err != nil || len(accounts) != 0 { t.Fatalf("domain preference restored deleted account: %v, %v", accounts, err) }
}

func TestReorderAccountsRejectsDuplicatesWithoutLosingRecords(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	if err := db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil { t.Fatal(err) }
	s := NewService(settings.NewStore(conn), nil, nil)
	if err := s.saveRecords(ctx, []accountRecord{
		{ID: "a", APIKeyEnc: "key-a", SortOrder: 0},
		{ID: "b", APIKeyEnc: "key-b", SortOrder: 1},
	}); err != nil { t.Fatal(err) }
	for _, ids := range [][]string{{"a", "a"}, {"a", "unknown"}, {"a"}, {"a", "b", "b"}} {
		if err := s.ReorderAccounts(ctx, ids); err == nil { t.Fatalf("accepted invalid order: %v", ids) }
		rows, err := s.loadRecords(ctx)
		if err != nil || len(rows) != 2 || rows[0].ID != "a" || rows[1].ID != "b" || rows[1].APIKeyEnc != "key-b" {
			t.Fatalf("invalid reorder mutated stored accounts: %+v, %v", rows, err)
		}
	}
	if err := s.ReorderAccounts(ctx, []string{"b", "a"}); err != nil { t.Fatal(err) }
	rows, err := s.loadRecords(ctx)
	if err != nil || len(rows) != 2 || rows[0].ID != "b" || rows[0].SortOrder != 0 || rows[1].SortOrder != 1 || rows[0].APIKeyEnc != "key-b" {
		t.Fatalf("valid reorder: %+v, %v", rows, err)
	}
}
