package api

import (
	"context"
	"net/http"
	"net/url"
)

type Piece struct {
	ID      string `json:"id"`
	Project string `json:"project"`
}

type PieceHolder struct {
	ID        string `json:"id"`
	Project   string `json:"project"`
	Workspace string `json:"workspace"`
}

type PieceProjectRequest struct {
	Project string `json:"project"`
}

type PieceListResponse struct {
	Pieces []Piece `json:"pieces"`
}

type PieceHolderResponse struct {
	Piece PieceHolder `json:"piece"`
}

func workspacePiecePath(workspace, id string) string {
	return workspacePath(workspace) + "/pieces/" + url.PathEscape(id)
}

func (c *Client) AssignPiece(ctx context.Context, workspace, id, project string) error {
	return c.do(ctx, http.MethodPut, workspacePiecePath(workspace, id), PieceProjectRequest{Project: project}, nil)
}

func (c *Client) ReleasePiece(ctx context.Context, workspace, id string) error {
	return c.do(ctx, http.MethodDelete, workspacePiecePath(workspace, id), nil, nil)
}

func (c *Client) ListPieces(ctx context.Context, workspace string) ([]Piece, error) {
	var out PieceListResponse
	if err := c.do(ctx, http.MethodGet, workspacePath(workspace)+"/pieces", nil, &out); err != nil {
		return nil, err
	}
	return out.Pieces, nil
}

func (c *Client) PieceHolder(ctx context.Context, host, id string) (PieceHolder, error) {
	path, err := hostPath(host)
	if err != nil {
		return PieceHolder{}, err
	}
	var out PieceHolderResponse
	err = c.do(ctx, http.MethodGet, path+"/pieces/"+url.PathEscape(id), nil, &out)
	return out.Piece, err
}

func (c *Client) SetPieceProject(ctx context.Context, host, id, project string) error {
	path, err := hostPath(host)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, path+"/pieces/"+url.PathEscape(id)+"/project", PieceProjectRequest{Project: project}, nil)
}
