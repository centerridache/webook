package main

import (
	"context"
	"database/sql"
	"flag"
	"log"
	"time"

	searchv1 "github.com/webook-project/webook/webook/api/proto/gen/search/v1"
	_ "github.com/go-sql-driver/mysql"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type userRow struct {
	ID       int64
	Email    sql.NullString
	Nickname sql.NullString
	Phone    sql.NullString
}

type articleRow struct {
	ID      int64
	Title   string
	Status  int32
	Content string
}

func main() {
	var (
		mysqlDSN   string
		searchAddr string
		timeoutSec int
	)
	flag.StringVar(&mysqlDSN, "mysql_dsn", "root:root@tcp(localhost:13316)/webook?parseTime=true", "MySQL DSN")
	flag.StringVar(&searchAddr, "search_addr", "localhost:50052", "search SyncService gRPC address")
	flag.IntVar(&timeoutSec, "timeout_sec", 12, "single RPC timeout seconds")
	flag.Parse()

	db, err := sql.Open("mysql", mysqlDSN)
	if err != nil {
		log.Fatalf("open mysql failed: %v", err)
	}
	defer db.Close()
	if err = db.Ping(); err != nil {
		log.Fatalf("ping mysql failed: %v", err)
	}

	cc, err := grpc.NewClient(searchAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("dial search failed: %v", err)
	}
	defer cc.Close()
	syncClient := searchv1.NewSyncServiceClient(cc)

	if err = backfillUsers(db, syncClient, timeoutSec); err != nil {
		log.Fatalf("backfill users failed: %v", err)
	}
	if err = backfillArticles(db, syncClient, timeoutSec); err != nil {
		log.Fatalf("backfill articles failed: %v", err)
	}
	log.Println("backfill done")
}

func backfillUsers(db *sql.DB, client searchv1.SyncServiceClient, timeoutSec int) error {
	rows, err := db.Query("SELECT id, email, nickname, phone FROM users")
	if err != nil {
		return err
	}
	defer rows.Close()

	var count int
	for rows.Next() {
		var u userRow
		if err = rows.Scan(&u.ID, &u.Email, &u.Nickname, &u.Phone); err != nil {
			return err
		}
		err = callWithRetry(3, func() error {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
			defer cancel()
			_, e := client.InputUser(ctx, &searchv1.InputUserRequest{
				User: &searchv1.User{
					Id:       u.ID,
					Email:    nullToString(u.Email),
					Nickname: nullToString(u.Nickname),
					Phone:    nullToString(u.Phone),
				},
			})
			return e
		})
		if err != nil {
			log.Printf("backfill user failed, id=%d, err=%v", u.ID, err)
			return err
		}
		count++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	log.Printf("backfilled users: %d", count)
	return nil
}

func backfillArticles(db *sql.DB, client searchv1.SyncServiceClient, timeoutSec int) error {
	rows, err := db.Query("SELECT id, title, status, content FROM published_articles WHERE status = 2")
	if err != nil {
		return err
	}
	defer rows.Close()

	var count int
	for rows.Next() {
		var a articleRow
		if err = rows.Scan(&a.ID, &a.Title, &a.Status, &a.Content); err != nil {
			return err
		}
		err = callWithRetry(3, func() error {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
			defer cancel()
			_, e := client.InputArticle(ctx, &searchv1.InputArticleRequest{
				Article: &searchv1.Article{
					Id:      a.ID,
					Title:   a.Title,
					Status:  a.Status,
					Content: a.Content,
				},
			})
			return e
		})
		if err != nil {
			log.Printf("backfill article failed, id=%d, err=%v", a.ID, err)
			return err
		}
		count++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	log.Printf("backfilled articles: %d", count)
	return nil
}

func nullToString(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

func callWithRetry(times int, fn func() error) error {
	var err error
	backoff := 300 * time.Millisecond
	for i := 0; i < times; i++ {
		err = fn()
		if err == nil {
			return nil
		}
		time.Sleep(backoff)
		backoff *= 2
	}
	return err
}

