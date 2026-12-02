#!/usr/bin/env bash
# Build do painel no Render (plano gratuito). Roda a cada deploy.
set -o errexit

pip install -r requirements.txt
python manage.py collectstatic --noinput
python manage.py migrate --noinput
