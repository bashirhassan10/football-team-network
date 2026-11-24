package accountstate

import (
 "context"
 "time"
 "github.com/jackc/pgx/v5"
)

const namespace = -14596401
// Transaction-scoped leases keep backend affinity through transaction poolers.
// Protected requests hold a shared lease; maintenance uses an exclusive lease.
// Commit/rollback releases the lock automatically, including after failures.
type Lease struct{Tx pgx.Tx}
func Acquire(ctx context.Context,db *pgx.Conn,teamID int,shared bool)(*Lease,bool,error){
 tx,err:=db.Begin(ctx);if err!=nil{return nil,false,err}
 query:=`SELECT pg_try_advisory_xact_lock($1::integer,$2::integer)`
 if shared{query=`SELECT pg_try_advisory_xact_lock_shared($1::integer,$2::integer)`}
 var locked bool;err=tx.QueryRow(ctx,query,namespace,teamID).Scan(&locked)
 if err!=nil||!locked{lease:=&Lease{tx};lease.Release();return nil,false,err}
 return &Lease{tx},true,nil
}
func(l *Lease)Release(){if l==nil{return};ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel();_ = l.Tx.Rollback(ctx)}
