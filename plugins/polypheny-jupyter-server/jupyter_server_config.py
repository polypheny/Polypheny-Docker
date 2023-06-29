import os
import stat
import subprocess

from jupyter_core.paths import jupyter_data_dir

c = get_config()
c.ServerApp.ip = "0.0.0.0"
c.ServerApp.open_browser = False

c.FileContentsManager.delete_to_trash = False

c.IdentityProvider.token = 'ee02b26914e917defffbca568ba8450442b4c5f4c65d6ce8' # a random token

# Fix for CORS
c.ServerApp.allow_credentials = True # allow cookie authentication
c.ServerApp.allow_origin = '*' # allow all origins