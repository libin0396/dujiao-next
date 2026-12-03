package contenthttp

import (
	"context"
	"errors"
	"strconv"

	"github.com/dujiao-next/internal/constants"
	contentapp "github.com/dujiao-next/internal/modules/content/application"
	contentcontract "github.com/dujiao-next/internal/modules/content/contract"
	contentdomain "github.com/dujiao-next/internal/modules/content/domain"
	contentpresenter "github.com/dujiao-next/internal/modules/content/transport/presenter"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

// PublicPostQueries 是公开 Content Handler 实际需要的文章读取能力。
type PublicPostQueries interface {
	ListPublic(ctx context.Context, query contentapp.PublicPostQuery) ([]contentdomain.Post, int64, error)
	GetPublicBySlug(ctx context.Context, slug string) (*contentdomain.Post, error)
	ListRelatedProducts(ctx context.Context, postID uint) ([]contentcontract.RelatedProduct, error)
}

// PublicPostCategoryQueries 是公开 Handler 实际需要的分类读取能力。
type PublicPostCategoryQueries interface {
	ListActive(ctx context.Context) ([]contentdomain.PostCategory, error)
}

// PublicBannerQueries 是公开 Handler 实际需要的 Banner 读取能力。
type PublicBannerQueries interface {
	ListPublic(ctx context.Context, query contentapp.PublicBannerQuery) ([]contentdomain.Banner, error)
}

// PublicHandler 处理 Content 公开 HTTP 接口，仅持有窄用例依赖。
type PublicHandler struct {
	posts      PublicPostQueries
	categories PublicPostCategoryQueries
	banners    PublicBannerQueries
}

// NewPublicHandler 创建公开 Content Handler。
func NewPublicHandler(posts PublicPostQueries, categories PublicPostCategoryQueries, banners PublicBannerQueries) *PublicHandler {
	return &PublicHandler{posts: posts, categories: categories, banners: banners}
}

// GetPosts 获取公开文章或公告列表。
func (h *PublicHandler) GetPosts(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)
	posts, pagination, err := h.ListPublicPosts(c.Request.Context(), c.Query("type"), c.Query("search"), page, pageSize)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.post_fetch_failed", err)
		return
	}

	response.SuccessWithPage(c, posts, pagination)
}

func (h *PublicHandler) ListPublicPosts(ctx context.Context, postType, search string, page, pageSize int) ([]contentpresenter.PostResp, response.Pagination, error) {
	posts, total, err := h.posts.ListPublic(ctx, contentapp.PublicPostQuery{Type: postType, Search: search, Page: page, PageSize: pageSize})
	if err != nil {
		return nil, response.Pagination{}, err
	}
	return contentpresenter.NewPostRespList(posts), response.BuildPagination(page, pageSize, total), nil
}

// GetPostBySlug 根据 slug 获取公开文章详情。
func (h *PublicHandler) GetPostBySlug(c *gin.Context) {
	requestContext := c.Request.Context()
	post, err := h.posts.GetPublicBySlug(requestContext, c.Param("slug"))
	if err != nil {
		if errors.Is(err, contentcontract.ErrNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.post_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.post_fetch_failed", err)
		return
	}

	result := contentpresenter.NewPostResp(post)
	if post.Type == constants.PostTypeBlog {
		products, relatedErr := h.posts.ListRelatedProducts(requestContext, post.ID)
		if relatedErr == nil {
			result.RelatedProducts = contentpresenter.NewRelatedProductCardList(products)
		}
	}
	response.Success(c, result)
}

// GetPublicBanners 获取公开 Banner 列表。
func (h *PublicHandler) GetPublicBanners(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	banners, err := h.ListPublicBanners(c.Request.Context(), c.DefaultQuery("position", constants.BannerPositionHomeHero), limit)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.banner_fetch_failed", err)
		return
	}
	response.Success(c, banners)
}

func (h *PublicHandler) ListPublicBanners(ctx context.Context, position string, limit int) ([]contentpresenter.BannerResp, error) {
	banners, err := h.banners.ListPublic(ctx, contentapp.PublicBannerQuery{Position: position, Limit: limit})
	if err != nil {
		return nil, err
	}
	return contentpresenter.NewBannerRespList(banners), nil
}

// GetPostCategories 获取公开文章分类平铺列表。
func (h *PublicHandler) GetPostCategories(c *gin.Context) {
	categories, err := h.categories.ListActive(c.Request.Context())
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.post_category_fetch_failed", err)
		return
	}
	response.Success(c, newPostCategoryDTOs(categories))
}
