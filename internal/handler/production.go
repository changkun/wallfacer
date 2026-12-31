// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
)

var failSourceFolder = failure.New(failure.Unprocessable, "production_folder_invalid",
	"Choose a folder of the workspace.")

// failProduction answers a request that asked for production and got err.
func failProduction(w http.ResponseWriter, r *http.Request, err error) {
	refuse(w, r, core.ProductionRefusal(err))
}

// GetProduction answers with what is wrong in production, and with which releases and tasks
// it has to do.
func (b *Board) GetProduction(w http.ResponseWriter, r *http.Request) {
	soon, enough := context.WithTimeout(r.Context(), core.ProductionSoon)
	defer enough()
	states, err := b.Production.Read(soon, core.ProductionSeen)
	if err != nil {
		failProduction(w, r, err)
		return
	}
	var sources []shipping.Source
	var work []shipping.Work
	if len(states) > 0 {
		sources, work = b.WhatShipped(r.Context())
	}
	reply.JSON(w, http.StatusOK, b.Origins().Production(r.Context(), states, sources, work, time.Now()))
}

// ConnectProduction connects a source to the workspace when it answers.
func (b *Board) ConnectProduction(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Kind production.Kind `json:"kind"`
		// Each kind has some of the others.
		Address      string `json:"address,omitzero"`
		Organization string `json:"organization,omitzero"`
		Project      string `json:"project,omitzero"`
		Environment  string `json:"environment,omitzero"`
		Command      string `json:"command,omitzero"`
		Folder       string `json:"folder,omitzero"`
		Key          string `json:"key,omitzero"`
	}](w, r)
	if !ok {
		return
	}
	if req.Kind == production.Command && !slices.Contains(b.Folders(), req.Folder) {
		fail(w, r, failSourceFolder, nil)
		return
	}
	source, err := b.Production.Connect(r.Context(), production.Source{
		Kind: req.Kind, Address: req.Address, Organization: req.Organization, Project: req.Project,
		Environment: req.Environment, Command: req.Command, Folder: req.Folder,
	}, req.Key)
	if err != nil {
		failProduction(w, r, err)
		return
	}
	b.SetUpErrors(r.Context(), source)
	b.SettingsChanged()
	reply.JSON(w, http.StatusCreated, source)
}

// ForgetProduction takes a source away, with its key.
func (b *Board) ForgetProduction(w http.ResponseWriter, r *http.Request) {
	if err := b.Production.Forget(r.PathValue("source")); err != nil {
		failProduction(w, r, err)
		return
	}
	b.SettingsChanged()
	w.WriteHeader(http.StatusNoContent)
}

// GetProductionError answers with all that is known about one error.
func (b *Board) GetProductionError(w http.ResponseWriter, r *http.Request) {
	details, err := b.LookIntoError(r.Context(), r.PathValue("source"), r.PathValue("error"))
	if err != nil {
		failProduction(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, details)
}

// PutErrorAside hides an error until it happens in a newer release.
func (b *Board) PutErrorAside(w http.ResponseWriter, r *http.Request) {
	if err := b.Production.PutAside(r.PathValue("source"), r.PathValue("error")); err != nil {
		failProduction(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sendProduction tells the client that what is wrong in production is not as it was. It asks for
// what it shows of that itself.
func (s *boardStream) sendProduction() error { return s.out.JSON("production", struct{}{}) }
