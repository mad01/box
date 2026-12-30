#!/bin/sh
# Prints the diff of pull request $1. With GitHub this would be: gh pr diff "$1"
case "$1" in
12) cat <<'DIFF'
diff --git a/pay/charge.go b/pay/charge.go
--- a/pay/charge.go
+++ b/pay/charge.go
@@ -18,4 +18,9 @@ func (c *Client) Charge
-	return c.send(ctx, order)
+	for try := 1; try <= maxTries; try++ {
+		err = c.send(ctx, order)
+		if !errors.Is(err, ErrTimeout) {
+			return err
+		}
+	}
+	return err
 }
DIFF
;;
31) cat <<'DIFF'
diff --git a/src/Header.tsx b/src/Header.tsx
--- a/src/Header.tsx
+++ b/src/Header.tsx
@@ -9,3 +9,6 @@ export function Header
-  <CartIcon />
+  <CartIcon />
+  {cart.total > 0 && (
+    <Price value={cart.total} />
+  )}
DIFF
;;
*) cat <<'DIFF'
diff --git a/queue/queue.go b/queue/queue.go
--- a/queue/queue.go
+++ b/queue/queue.go
@@ -4,5 +4,3 @@ import (
-	"acme/worker/oldqueue"
 	"acme/worker/queue"
-	"acme/worker/bridge"
 )
DIFF
;;
esac
