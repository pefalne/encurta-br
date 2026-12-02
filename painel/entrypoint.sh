#!/bin/sh
# Aplica as migrações (que criam as tabelas lidas pelo redirecionador)
# e, se SEMEAR_DEMO=1, cria os dados de demonstração.
set -e

python manage.py migrate --noinput

if [ "${SEMEAR_DEMO:-0}" = "1" ]; then
  python manage.py semear
fi

exec "$@"
