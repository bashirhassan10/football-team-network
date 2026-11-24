package accountstate

import (
 "context"
 "github.com/jackc/pgx/v5"
)

const namespace = -14596401
// Protected team requests hold a shared session lock until their handler exits.
// Deactivation and erasure hold the exclusive lock, preventing late writes from
// requests authenticated before deactivation. Connection close also releases it.
func TryLock(ctx context.Context,db *pgx.Conn,teamID int,shared bool)(bool,error){
 query:=`SELECT pg_try_advisory_lock($1::integer,$2::integer)`
 if shared{query=`SELECT pg_try_advisory_lock_shared($1::integer,$2::integer)`}
 var locked bool;err:=db.QueryRow(ctx,query,namespace,teamID).Scan(&locked);return locked,err
}
func Unlock(ctx context.Context,db *pgx.Conn,teamID int,shared bool){
 query:=`SELECT pg_advisory_unlock($1::integer,$2::integer)`
 if shared{query=`SELECT pg_advisory_unlock_shared($1::integer,$2::integer)`}
 _,_ = db.Exec(ctx,query,namespace,teamID)
}
