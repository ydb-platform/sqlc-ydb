{-# LANGUAGE OverloadedStrings #-}
module Main where

import Control.Exception (bracket, bracket_, finally, try)
import Control.Monad (unless, void)
import qualified Data.ByteString as B
import qualified Data.Text as T
import Database.HDBC
import Database.HDBC.ODBC (Connection, connectODBC, setAutoCommit)
import System.Environment (getEnv)
import System.IO.Error (ioeGetErrorString)

import Queries

expect :: (Eq a, Show a) => a -> IO a -> IO ()
expect expected action = do
  actual <- action
  unless (expected == actual) $
    fail ("expected " ++ show expected ++ ", got " ++ show actual)

main :: IO ()
main = do
  dsn <- getEnv "ODBC_CONNECTION_STRING"
  schema <- readFile "examples/odbc/schema.sql"
  bracket (connectODBC dsn) disconnect $ \db -> do
    void (setAutoCommit db True)
    bracket_ (runRaw db schema) (runRaw db "DROP TABLE odbc_authors") $ do
      singleQueries db
      transactions db

singleQueries :: Connection -> IO ()
singleQueries db = do
  expect [] (listAuthors db)
  expect Nothing (getAuthor db 1)
  let name = "Книга 🌍"
      bio = Just (T.replicate 5000 "Я")
  upsertAuthor db maxBound name bio
  upsertAuthor db minBound "x" Nothing
  expect (Just (GetAuthorRow minBound "x" Nothing)) (getAuthor db minBound)
  expect (Just (GetAuthorRow maxBound name bio)) (getAuthor db maxBound)
  expect [ListAuthorsRow minBound "x", ListAuthorsRow maxBound name] (listAuthors db)
  upsertAuthor db maxBound "x" Nothing
  duplicate <- try (findAuthorByName db "x")
  case duplicate of
    Left err -> expect "findAuthorByName: expected at most one row" (pure (ioeGetErrorString err))
    Right _ -> fail "expected :one to reject multiple rows"
  expect (Just (DeleteAuthorRow maxBound)) (deleteAuthor db maxBound)
  expect Nothing (getAuthor db maxBound)
  upsertAuthor db minBound "" (Just "\0")
  expect (Just (GetAuthorRow minBound "" (Just "\0"))) (getAuthor db minBound)
  let echo n flag bytes score =
        expect (Just (EchoValuesRow n flag bytes score n)) (echoValues db n flag bytes score)
  echo minBound True (Just (B.pack [0, 1, 128, 255])) (Just 2.5)
  echo maxBound False Nothing Nothing
  echo 0 True (Just B.empty) (Just (1/0))
  echo (-1) False (Just (B.singleton 120)) (Just (-1/0))

transactions :: Connection -> IO ()
transactions db = do
  void (setAutoCommit db False)
  flip finally (void (setAutoCommit db True)) $ do
    upsertAuthor db 2 "pending" Nothing
    expect (Just (GetAuthorRow 2 "pending" Nothing)) (getAuthor db 2)
    rollback db
    expect Nothing (getAuthor db 2)
    upsertAuthor db 2 "committed" Nothing
    commit db
  expect (Just (GetAuthorRow 2 "committed" Nothing)) (getAuthor db 2)
