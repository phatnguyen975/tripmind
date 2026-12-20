package matchingapi

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/phatnguyen975/tripmind/backend/internal/httpapi"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

func registerBlockRoutes(router *gin.Engine, auth accounts.Authorization, svc BlockManager) {
	guard := requireActiveMember(auth)
	router.GET(blocksPath, guard, handleListBlocks(svc))
	router.PUT(blockMemberPath, guard, handleBlockMember(svc))
	router.DELETE(blockMemberPath, guard, handleUnblockMember(svc))
}

func handleBlockMember(svc BlockManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		res, err := svc.Block(c.Request.Context(), actor, c.Param("memberId"))
		if err != nil {
			writeMatchingErrorWithPointer(c, err, "/memberId", "You cannot block your own account.", "Provide a valid UUID for memberId.")
			return
		}
		status := http.StatusOK
		if res.Created {
			status = http.StatusCreated
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(status, blockedMemberBody(res.Member))
	}
}

func handleUnblockMember(svc BlockManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		if err := svc.Unblock(c.Request.Context(), actor, c.Param("memberId")); err != nil {
			writeMatchingErrorWithPointer(c, err, "/memberId", "Provide a valid UUID for memberId.", "Provide a valid UUID for memberId.")
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Status(http.StatusNoContent)
	}
}

func handleListBlocks(svc BlockManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := actorFromContext(c)
		if !ok {
			httpapi.WriteInternalError(c)
			return
		}
		query, ok := parseBlocksQuery(c)
		if !ok {
			writeInvalidMatchingQuery(c)
			return
		}
		page, err := svc.List(c.Request.Context(), actor, query)
		if err != nil {
			writeMatchingError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, blockedMemberPageBody(page))
	}
}

func parseBlocksQuery(c *gin.Context) (matching.ListBlocksQuery, bool) {
	values, unreadable := readQuery(c.Request.URL.RawQuery)
	var query matching.ListBlocksQuery
	if len(unreadable) > 0 {
		return query, false
	}
	for key, list := range values {
		if len(list) != 1 {
			return matching.ListBlocksQuery{}, false
		}
		switch key {
		case "limit":
			n, err := strconv.Atoi(list[0])
			if err != nil {
				return matching.ListBlocksQuery{}, false
			}
			query.Limit = &n
		case "cursor":
			v := list[0]
			query.Cursor = &v
		default:
			return matching.ListBlocksQuery{}, false
		}
	}
	return query, true
}

func writeInvalidMatchingQuery(c *gin.Context) {
	httpapi.WriteProblemKind(c, http.StatusBadRequest, "invalid-matching-query",
		"Invalid matching query", "Provide valid limit and cursor parameters.")
}
